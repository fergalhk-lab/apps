// Package config defines the repository CI configuration (config.yaml).
package config

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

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

// Load reads, parses and validates the config file at path.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("reading %s: %w", path, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parsing %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validating %s: %w", path, err)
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
			if s.SyncDirectory != nil && !validDestination(s.SyncDirectory.Destination) {
				errs = append(errs, fmt.Errorf("%s: invalid syncDirectory destination %q", stepWhere, s.SyncDirectory.Destination))
			}
		}
	}
	return errs
}

func validDestination(dst string) bool {
	if c := path.Clean(dst); c == "." || c == "/" {
		return false
	}
	for _, el := range strings.Split(dst, "/") {
		if el == ".." {
			return false
		}
	}
	return true
}

// AllWatchPaths returns the paths whose changes should trigger this app's pipeline.
func (a App) AllWatchPaths() []string {
	return append([]string{a.Path, "go.mod", "go.sum"}, a.WatchPaths...)
}
