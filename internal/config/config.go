// Package config provides severity configuration loading from YAML files.
// It supports global, local repo, and remote config sources with defined
// precedence: narrower scope (more specific) overrides broader scope.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Suree33/gh-pr-todo/internal/pathfilter"
	"github.com/Suree33/gh-pr-todo/internal/todotype"
	"gopkg.in/yaml.v3"
)

// Config holds parsed severity overrides, ignored types, and ignored paths from configuration files.
type Config struct {
	Severities  map[string]todotype.Severity
	Ignored     map[string]bool
	IgnorePaths []string
	Found       bool // true if at least one config file was found and parsed
}

// File represents the YAML configuration file schema.
type File struct {
	Severity    map[string][]string `yaml:"severity"`
	Ignore      []string            `yaml:"ignore"`
	IgnorePaths stringList          `yaml:"ignore_paths"`
}

type stringList []string

func (l *stringList) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.SequenceNode {
		return fmt.Errorf("expected a sequence")
	}
	items := make([]string, 0, len(value.Content))
	for _, entry := range value.Content {
		if entry.Tag == "!!null" {
			return fmt.Errorf("ignore_paths entry is empty")
		}
		var item string
		if err := entry.Decode(&item); err != nil {
			return err
		}
		items = append(items, item)
	}
	*l = items
	return nil
}

// Parse parses YAML config data and validates top-level keys, severity values,
// and the ignore list. source is used in error messages to identify the file origin.
func Parse(data []byte, source string) (Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return Config{Found: true}, nil
		}
		return Config{}, fmt.Errorf("%s: invalid YAML: %w", source, err)
	}

	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil {
		return Config{}, fmt.Errorf("%s: multiple YAML documents are not supported; use a single document", source)
	} else if !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("%s: invalid YAML: %w", source, err)
	}

	var f File
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		root := derefAlias(doc.Content[0])
		if err := validateTopLevelKeys(root, source, make(map[*yaml.Node]bool)); err != nil {
			return Config{}, err
		}

		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
			return Config{}, fmt.Errorf("%s: invalid YAML: %w", source, err)
		}
	}

	cfg := Config{Found: true}

	// Parse severity overrides
	if len(f.Severity) > 0 {
		severities := make(map[string]todotype.Severity)
		for levelStr, typeNames := range f.Severity {
			normalizedLevel := strings.ToLower(strings.TrimSpace(levelStr))
			sev, ok := todotype.ParseSeverity(levelStr)
			if !ok {
				return Config{}, fmt.Errorf("%s: invalid severity key %q: allowed values are notice, warning, error",
					source, levelStr)
			}

			for _, normalizedType := range todotype.NormalizeConfiguredTypes(typeNames) {
				if normalizedType == "" {
					return Config{}, fmt.Errorf("%s: type name is empty in severity %q", source, normalizedLevel)
				}

				if existingSev, exists := severities[normalizedType]; exists && existingSev != sev {
					return Config{}, fmt.Errorf("%s: type %q appears under multiple severity levels (%s and %s)",
						source, normalizedType, existingSev, sev)
				}
				severities[normalizedType] = sev
			}
		}
		cfg.Severities = severities
	}

	// Parse ignore list
	if len(f.Ignore) > 0 {
		ignored := make(map[string]bool)
		for _, normalized := range todotype.NormalizeConfiguredTypes(f.Ignore) {
			if normalized == "" {
				return Config{}, fmt.Errorf("%s: type name is empty in ignore list", source)
			}
			ignored[normalized] = true
		}
		cfg.Ignored = ignored
	}

	if len(f.IgnorePaths) > 0 {
		ignorePaths := make([]string, 0, len(f.IgnorePaths))
		for _, pattern := range f.IgnorePaths {
			normalized, err := pathfilter.NormalizePattern(pattern)
			if err != nil {
				return Config{}, fmt.Errorf("%s: invalid ignore_paths entry %q: %w", source, pattern, err)
			}
			ignorePaths = append(ignorePaths, normalized)
		}
		cfg.IgnorePaths = ignorePaths
	}

	return cfg, nil
}

func validateTopLevelKeys(mapping *yaml.Node, source string, seen map[*yaml.Node]bool) error {
	if mapping == nil || mapping.Kind != yaml.MappingNode || seen[mapping] {
		return nil
	}
	seen[mapping] = true

	for i := 0; i+1 < len(mapping.Content); i += 2 {
		keyNode := derefAlias(mapping.Content[i])
		if keyNode.Kind == yaml.ScalarNode && keyNode.Tag == "!!merge" {
			valNode := derefAlias(mapping.Content[i+1])
			switch valNode.Kind {
			case yaml.MappingNode:
				if err := validateTopLevelKeys(valNode, source, seen); err != nil {
					return err
				}
			case yaml.SequenceNode:
				for _, elem := range valNode.Content {
					elem = derefAlias(elem)
					if elem.Kind == yaml.MappingNode {
						if err := validateTopLevelKeys(elem, source, seen); err != nil {
							return err
						}
					}
				}
			}
			continue
		}
		if keyNode.Kind != yaml.ScalarNode {
			return fmt.Errorf("%s: invalid non-string config key: allowed keys are severity, ignore, ignore_paths", source)
		}
		if keyNode.Tag != "!!str" {
			return fmt.Errorf("%s: unknown config key %q: allowed keys are severity, ignore, ignore_paths", source, keyNode.Value)
		}
		switch keyNode.Value {
		case "severity", "ignore", "ignore_paths":
		default:
			return fmt.Errorf("%s: unknown config key %q: allowed keys are severity, ignore, ignore_paths", source, keyNode.Value)
		}
	}
	return nil
}

func derefAlias(node *yaml.Node) *yaml.Node {
	for node != nil && node.Kind == yaml.AliasNode && node.Alias != nil {
		node = node.Alias
	}
	return node
}

// discoverRepoRoot walks up from cwd looking for a .git directory or file.
func discoverRepoRoot(cwd string) (string, bool) {
	dir := cwd
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			// Reached filesystem root
			break
		}
		dir = parent
	}
	return "", false
}

// DefaultConfigYAML returns the default configuration YAML content matching
// the runtime default severity policy.
func DefaultConfigYAML() []byte {
	return []byte(`severity:
  notice:
    - TODO
    - NOTE
  warning:
    - FIXME
    - HACK
    - XXX
    - BUG
  error: []
ignore: []
ignore_paths: []
`)
}

// GlobalPath returns the global config file path for the given user config
// directory. Returns an error if userConfigDir is empty.
func GlobalPath(userConfigDir string) (string, error) {
	if userConfigDir == "" {
		return "", fmt.Errorf("user config directory is empty")
	}
	return filepath.Join(userConfigDir, "gh-pr-todo", "config.yml"), nil
}

// RepoRootPath returns the path to .gh-pr-todo.yml at the root of the
// repository containing cwd. Returns an error if cwd is not inside a Git
// repository.
func RepoRootPath(cwd string) (string, error) {
	repoRoot, found := discoverRepoRoot(cwd)
	if !found {
		return "", fmt.Errorf("not inside a Git repository")
	}
	return filepath.Join(repoRoot, ".gh-pr-todo.yml"), nil
}

// RepoNarrowPath returns the path to .github/gh-pr-todo.yml at the root of
// the repository containing cwd. Returns an error if cwd is not inside a
// Git repository.
func RepoNarrowPath(cwd string) (string, error) {
	repoRoot, found := discoverRepoRoot(cwd)
	if !found {
		return "", fmt.Errorf("not inside a Git repository")
	}
	return filepath.Join(repoRoot, ".github", "gh-pr-todo.yml"), nil
}

// WriteDefault writes the default config YAML to path. If force is false,
// it refuses to overwrite an existing file. Parent directories are created
// as needed.
func WriteDefault(path string, force bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("creating directory for %s: %w", path, err)
	}

	flags := os.O_WRONLY | os.O_CREATE
	if force {
		flags |= os.O_TRUNC
	} else {
		flags |= os.O_EXCL
	}

	f, err := os.OpenFile(path, flags, 0644)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("%s already exists; use --force to overwrite", path)
		}
		return fmt.Errorf("creating %s: %w", path, err)
	}
	return writeAndClose(f, path, DefaultConfigYAML())
}

func writeAndClose(f io.WriteCloser, path string, data []byte) error {
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", path, err)
	}
	return nil
}

// LoadGlobal loads the user-level global config file if it exists.
// Returns an empty/nil-map Config if the file does not exist.
func LoadGlobal(userConfigDir string) (Config, error) {
	globalPath, err := GlobalPath(userConfigDir)
	if err != nil {
		return Config{}, nil
	}
	data, err := os.ReadFile(globalPath)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, nil
		}
		return Config{}, fmt.Errorf("reading %s: %w", globalPath, err)
	}
	return Parse(data, globalPath)
}

// LoadLocal loads config from global, repo root, and repo .github paths
// with whole-file replacement: each existing file replaces the entire
// previous config. Precedence (later wins):
// global < repo root .gh-pr-todo.yml < repo .github/gh-pr-todo.yml.
// If any repo config exists, global content does not survive.
// Missing files are silently ignored; parse errors are returned.
func LoadLocal(cwd, userConfigDir string) (Config, error) {
	// Repository root discovery happens before global loading so repo config can
	// replace global config without reading it at all.
	repoRoot, found := discoverRepoRoot(cwd)
	if !found {
		return LoadGlobal(userConfigDir)
	}

	// Narrower scope config replaces the repo-root config entirely, so prefer it
	// before reading or parsing the broader repo-root file.
	narrowPath := filepath.Join(repoRoot, ".github", "gh-pr-todo.yml")
	cfg, exists, err := loadFile(narrowPath)
	if err != nil {
		return Config{}, err
	}
	if exists {
		return cfg, nil
	}

	rootPath := filepath.Join(repoRoot, ".gh-pr-todo.yml")
	cfg, exists, err = loadFile(rootPath)
	if err != nil {
		return Config{}, err
	}
	if exists {
		return cfg, nil
	}

	return LoadGlobal(userConfigDir)
}

// loadFile reads and parses a config file at path. Missing files return
// exists=false and no error.
func loadFile(path string) (Config, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, false, nil
		}
		return Config{}, false, fmt.Errorf("reading %s: %w", path, err)
	}
	cfg, err := Parse(data, path)
	if err != nil {
		return Config{}, true, err
	}
	return cfg, true, nil
}
