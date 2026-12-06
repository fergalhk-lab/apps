package steps

import (
	"bytes"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/itchyny/gojq"
	"gopkg.in/yaml.v3"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

type yamlPatch struct {
	name string
	p    config.YAMLPatch
}

// NewYAMLPatch returns a step that sets one scalar in a YAML file, leaving every other byte intact.
func NewYAMLPatch(name string, p config.YAMLPatch) Step { return yamlPatch{name: name, p: p} }

func (y yamlPatch) Name() string { return y.name }

func (y yamlPatch) Apply(targetRoot string) (bool, error) {
	if c := filepath.Clean(y.p.Path); c == "." || !filepath.IsLocal(c) {
		return false, fmt.Errorf("step %q: path %q must be a local path below the repository root", y.name, y.p.Path)
	}
	file := filepath.Join(targetRoot, y.p.Path)
	value := os.ExpandEnv(y.p.Value)
	if value == "" {
		return false, fmt.Errorf("%s: key %s: value is empty after expanding %q", file, y.p.Key, y.p.Value)
	}

	data, err := os.ReadFile(file)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(file)
	if err != nil {
		return false, err
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return false, fmt.Errorf("%s: parse: %w", file, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return false, fmt.Errorf("%s: no YAML document (key %s)", file, y.p.Key)
	}

	path, err := findPath(data, y.p.Key)
	if err != nil {
		return false, fmt.Errorf("%s: key %s: %w", file, y.p.Key, err)
	}
	node, err := walk(&doc, path)
	if err != nil {
		return false, fmt.Errorf("%s: key %s: %w", file, y.p.Key, err)
	}
	if node.Kind != yaml.ScalarNode {
		return false, fmt.Errorf("%s: key %s is not a scalar", file, y.p.Key)
	}
	if node.Value == value {
		return false, nil
	}

	start, end, err := tokenRange(data, node)
	if err != nil {
		return false, fmt.Errorf("%s: key %s: %w", file, y.p.Key, err)
	}
	out := make([]byte, 0, len(data)+len(value))
	out = append(out, data[:start]...)
	out = append(out, strconv.Quote(value)...)
	out = append(out, data[end:]...)

	if err := os.WriteFile(file, out, info.Mode().Perm()); err != nil {
		return false, err
	}
	return true, nil
}

// findPath runs path(key) on the YAML document in data and returns the single path it yields.
func findPath(data []byte, key string) ([]any, error) {
	// Parse key on its own first so a key such as ".a) | (.b" cannot escape the path() wrapper.
	q, err := gojq.Parse(key)
	if err != nil {
		return nil, fmt.Errorf("invalid jq expression: %w", err)
	}
	q, err = gojq.Parse("path(" + q.String() + ")")
	if err != nil {
		return nil, fmt.Errorf("invalid jq expression: %w", err)
	}
	code, err := gojq.Compile(q)
	if err != nil {
		return nil, fmt.Errorf("invalid jq expression: %w", err)
	}
	var raw any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	input, err := jqValue(raw)
	if err != nil {
		return nil, err
	}

	var paths [][]any
	iter := code.Run(input)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			return nil, err
		}
		p, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("path is %T, not a list", v)
		}
		paths = append(paths, p)
	}
	switch len(paths) {
	case 0:
		return nil, errors.New("no match")
	case 1:
		return paths[0], nil
	default:
		return nil, fmt.Errorf("matched %d nodes, want exactly 1", len(paths))
	}
}

// jqValue converts a value decoded by yaml.v3 into one gojq accepts.
func jqValue(v any) (any, error) {
	switch v := v.(type) {
	case nil, bool, int, float64, string, *big.Int:
		return v, nil
	case int64:
		return int(v), nil
	case uint64:
		return new(big.Int).SetUint64(v), nil
	case time.Time:
		return v.Format(time.RFC3339Nano), nil
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			c, err := jqValue(e)
			if err != nil {
				return nil, err
			}
			out[i] = c
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			c, err := jqValue(e)
			if err != nil {
				return nil, err
			}
			out[k] = c
		}
		return out, nil
	case map[any]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			c, err := jqValue(e)
			if err != nil {
				return nil, err
			}
			out[fmt.Sprint(k)] = c
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported YAML value of type %T", v)
	}
}

// walk follows path (map keys and list indexes) from doc and returns the node it names,
// resolving aliases to their anchors.
//
// The path comes from a separate yaml.v3 decode of the file (see findPath), which expands
// merge keys (<<:). The node tree does not, so a path through a merged key is "not found":
// merge keys are not supported.
func walk(doc *yaml.Node, path []any) (*yaml.Node, error) {
	node := deref(doc.Content[0])
	for _, seg := range path {
		switch seg := seg.(type) {
		case string:
			if node.Kind != yaml.MappingNode {
				return nil, fmt.Errorf("parent of %q is not a mapping", seg)
			}
			var next *yaml.Node
			for i := 0; i+1 < len(node.Content); i += 2 {
				if node.Content[i].Value == seg {
					next = node.Content[i+1]
					break
				}
			}
			if next == nil {
				return nil, fmt.Errorf("%q not found", seg)
			}
			node = deref(next)
		case int:
			if node.Kind != yaml.SequenceNode {
				return nil, fmt.Errorf("parent of [%d] is not a list", seg)
			}
			i := seg
			if i < 0 { // jq counts negative indexes from the end
				i += len(node.Content)
			}
			if i < 0 || i >= len(node.Content) {
				return nil, fmt.Errorf("index [%d] not found", seg)
			}
			node = deref(node.Content[i])
		default:
			return nil, fmt.Errorf("unsupported path segment %v", seg)
		}
	}
	return node, nil
}

// deref follows aliases to their anchored node.
func deref(n *yaml.Node) *yaml.Node {
	for n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	return n
}

// tokenRange returns the byte range of the raw scalar token for node within data.
func tokenRange(data []byte, node *yaml.Node) (int, int, error) {
	if node.Style&^(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle|yaml.TaggedStyle) != 0 {
		return 0, 0, errors.New("unsupported scalar style")
	}

	// Find the byte offset of the start of line node.Line (1-based).
	lineStart := 0
	for i := 1; i < node.Line; i++ {
		n := bytes.IndexByte(data[lineStart:], '\n')
		if n < 0 {
			return 0, 0, errors.New("unsupported scalar: position outside file")
		}
		lineStart += n + 1
	}
	lineEnd := len(data)
	if n := bytes.IndexByte(data[lineStart:], '\n'); n >= 0 {
		lineEnd = lineStart + n
	}
	line := data[lineStart:lineEnd]

	// yaml.v3 columns count characters (runes), not bytes: walk node.Column-1 runes.
	off := 0
	for i := 1; i < node.Column; i++ {
		if off >= len(line) {
			return 0, 0, errors.New("unsupported scalar: position outside line")
		}
		_, size := utf8.DecodeRune(line[off:])
		off += size
	}
	rest := line[off:]

	// The node's column points at its properties (anchor "&x", explicit tag "!foo"), in either
	// order, when it has them: skip each one and the whitespace after it.
	for anchor, tag := node.Anchor != "", node.Style&yaml.TaggedStyle != 0; anchor || tag; {
		switch {
		case anchor && len(rest) > 0 && rest[0] == '&':
			anchor = false
		case tag && len(rest) > 0 && rest[0] == '!':
			tag = false
		default:
			return 0, 0, errors.New("unsupported scalar: unexpected node properties")
		}
		n := bytes.IndexAny(rest, " \t")
		if n < 0 {
			return 0, 0, errors.New("unsupported scalar: unexpected node properties")
		}
		ws := len(rest[n:]) - len(bytes.TrimLeft(rest[n:], " \t"))
		off += n + ws
		rest = line[off:]
	}

	switch {
	case node.Style&yaml.SingleQuotedStyle != 0:
		if len(rest) == 0 || rest[0] != '\'' {
			return 0, 0, errors.New("unsupported scalar")
		}
		for i := 1; i < len(rest); i++ {
			if rest[i] == '\'' {
				if i+1 < len(rest) && rest[i+1] == '\'' {
					i++
					continue
				}
				return lineStart + off, lineStart + off + i + 1, nil
			}
		}
	case node.Style&yaml.DoubleQuotedStyle != 0:
		if len(rest) == 0 || rest[0] != '"' {
			return 0, 0, errors.New("unsupported scalar")
		}
		for i := 1; i < len(rest); i++ {
			if rest[i] == '\\' {
				i++
				continue
			}
			if rest[i] == '"' {
				return lineStart + off, lineStart + off + i + 1, nil
			}
		}
	default:
		if node.Value == "" || !bytes.HasPrefix(rest, []byte(node.Value)) {
			return 0, 0, errors.New("unsupported scalar")
		}
		return lineStart + off, lineStart + off + len(node.Value), nil
	}
	return 0, 0, errors.New("unsupported scalar")
}
