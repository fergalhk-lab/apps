// Package config defines the repository CI configuration (config.yaml).
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/itchyny/gojq"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Common struct {
		ECR struct {
			PushIAMRoleARN string `yaml:"pushIAMRoleARN"`
			Region         string `yaml:"region"`
			ImagePrefix    string `yaml:"imagePrefix"`
		} `yaml:"ecr"`
	} `yaml:"common"`
	Apps []App `yaml:"apps"`
}

type App struct {
	Name          string         `yaml:"name"`
	Path          string         `yaml:"path"`
	Image         string         `yaml:"image"`
	WatchPaths    []string       `yaml:"watchPaths"`
	SetupCommands []string       `yaml:"setupCommands"`
	Tests         []Test         `yaml:"tests"`
	ReleaseSteps  []ReleaseGroup `yaml:"releaseSteps"`
}

type Test struct {
	Name string `yaml:"name" json:"name"`
	Run  string `yaml:"run"  json:"run"`
}

type UpdateStrategy string

const (
	DirectPush  UpdateStrategy = "DIRECT_PUSH"
	PullRequest UpdateStrategy = "PULL_REQUEST"
)

type ReleaseGroup struct {
	Repository     string         `yaml:"repository"`
	UpdateStrategy UpdateStrategy `yaml:"updateStrategy"`
	Steps          []ReleaseStep  `yaml:"steps"`
}

type ReleaseStep struct {
	Name          string         `yaml:"name"`
	YAMLPatch     *YAMLPatch     `yaml:"yamlPatch"`
	SyncDirectory *SyncDirectory `yaml:"syncDirectory"`
}

type YAMLPatch struct {
	Path  string `yaml:"path"`
	Key   string `yaml:"key"`
	Value string `yaml:"value"`
}

type SyncDirectory struct {
	Source      string `yaml:"source"`
	Destination string `yaml:"destination"`
}

type Repository struct {
	Owner string
	Name  string
}

// String returns "<owner>/<name>".
func (r Repository) String() string { return r.Owner + "/" + r.Name }

// Load reads, parses and validates the config file at file. Unknown keys are an error.
func Load(file string) (Config, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return Config{}, fmt.Errorf("reading %s: %w", file, err)
	}
	var cfg Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("parsing %s: %w", file, err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validating %s: %w", file, err)
	}
	return cfg, nil
}

// ParseRepository parses "github.com/<owner>/<name>".
func ParseRepository(s string) (Repository, error) {
	parts := strings.Split(s, "/")
	if len(parts) != 3 || parts[0] != "github.com" || parts[1] == "" || parts[2] == "" {
		return Repository{}, fmt.Errorf("repository %q must be of the form github.com/<owner>/<name>", s)
	}
	return Repository{Owner: parts[1], Name: parts[2]}, nil
}

// Validate checks every app's release steps, joining all errors found.
func (c Config) Validate() error {
	var errs []error
	for _, app := range c.Apps {
		errs = append(errs, app.validate()...)
	}
	return errors.Join(errs...)
}

func (a App) validate() []error {
	var errs []error
	seenRepos := map[string]bool{}
	owner := ""
	for gi, g := range a.ReleaseSteps {
		where := fmt.Sprintf("app %q group %d", a.Name, gi)
		repo, err := ParseRepository(g.Repository)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", where, err))
		} else {
			if owner == "" {
				owner = repo.Owner
			} else if owner != repo.Owner {
				errs = append(errs, fmt.Errorf("app %q: all release groups must target repositories with the same owner (%q vs %q)", a.Name, owner, repo.Owner))
			}
		}
		if seenRepos[g.Repository] {
			errs = append(errs, fmt.Errorf("app %q: repository %q appears in more than one group", a.Name, g.Repository))
		}
		seenRepos[g.Repository] = true

		switch g.UpdateStrategy {
		case DirectPush, PullRequest:
		default:
			errs = append(errs, fmt.Errorf("%s: invalid updateStrategy %q (want %s or %s)", where, g.UpdateStrategy, DirectPush, PullRequest))
		}

		seenNames := map[string]bool{}
		for si, s := range g.Steps {
			stepWhere := fmt.Sprintf("%s step %d", where, si)
			if s.Name == "" {
				errs = append(errs, fmt.Errorf("%s: name is required", stepWhere))
			} else {
				stepWhere = fmt.Sprintf("%s step %q", where, s.Name)
				if seenNames[s.Name] {
					errs = append(errs, fmt.Errorf("%s: duplicate step name", stepWhere))
				}
				seenNames[s.Name] = true
			}
			if (s.YAMLPatch == nil) == (s.SyncDirectory == nil) {
				errs = append(errs, fmt.Errorf("%s: must set exactly one of yamlPatch or syncDirectory", stepWhere))
			}
			if d := s.SyncDirectory; d != nil {
				if !localPath(d.Source) {
					errs = append(errs, fmt.Errorf("%s: syncDirectory source %q must be a local path below the repository root", stepWhere, d.Source))
				}
				if !localPath(d.Destination) {
					errs = append(errs, fmt.Errorf("%s: syncDirectory destination %q must be a local path below the repository root", stepWhere, d.Destination))
				}
			}
			if p := s.YAMLPatch; p != nil {
				if !localPath(p.Path) {
					errs = append(errs, fmt.Errorf("%s: yamlPatch path %q must be a local path below the repository root", stepWhere, p.Path))
				}
				if err := validJQ(p.Key); err != nil {
					errs = append(errs, fmt.Errorf("%s: yamlPatch key %q is not a valid jq expression: %w", stepWhere, p.Key, err))
				}
				if p.Value == "" {
					errs = append(errs, fmt.Errorf("%s: yamlPatch value is required", stepWhere))
				}
			}
		}
	}
	return errs
}

// localPath reports whether p names a path strictly below a root: relative, not the root
// itself, and with no ".." element.
func localPath(p string) bool {
	if c := filepath.Clean(p); c == "." || !filepath.IsLocal(c) {
		return false
	}
	for _, el := range strings.Split(filepath.ToSlash(p), "/") {
		if el == ".." {
			return false
		}
	}
	return true
}

// validJQ reports an error if key does not parse and compile as a jq expression.
func validJQ(key string) error {
	q, err := gojq.Parse(key)
	if err != nil {
		return err
	}
	_, err = gojq.Compile(q)
	return err
}

// pipelinePaths are the files that define the pipeline itself. A change to one
// of them releases every app.
var pipelinePaths = []string{"go.mod", "go.sum", "config.yaml", ".github/workflows/ci.yml", "util/ci/"}

// AllWatchPaths returns the paths whose changes should trigger this app's pipeline.
func (a App) AllWatchPaths() []string {
	return slices.Concat([]string{a.Path}, pipelinePaths, a.WatchPaths)
}
