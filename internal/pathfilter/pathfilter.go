// Package pathfilter validates and applies repository-relative path exclusion globs.
package pathfilter

import (
	"fmt"
	"path"
	"strings"

	"github.com/Suree33/gh-pr-todo/pkg/types"
	"github.com/bmatcuk/doublestar/v4"
)

// Matcher matches repository-relative slash-separated paths against validated
// exclusion patterns.
type Matcher struct {
	patterns []string
}

const (
	maxPatternLength = 512
	maxPatterns      = 256
)

// NormalizePattern validates and normalizes one repository-relative glob pattern.
func NormalizePattern(pattern string) (string, error) {
	trimmed := strings.TrimSpace(pattern)
	if trimmed == "" {
		return "", fmt.Errorf("pattern is empty")
	}
	if strings.ContainsRune(trimmed, 0) {
		return "", fmt.Errorf("pattern contains a NUL byte")
	}
	if strings.HasPrefix(trimmed, "/") {
		return "", fmt.Errorf("pattern must be repository-relative, not absolute")
	}
	if hasParentSegment(trimmed) {
		return "", fmt.Errorf("pattern must not contain '..'")
	}
	if hasUnescapedBrace(trimmed) {
		return "", fmt.Errorf("brace alternatives are not supported")
	}

	trailingDir := strings.HasSuffix(trimmed, "/")
	normalized := path.Clean(trimmed)
	if normalized == "." {
		return "", fmt.Errorf("pattern is empty")
	}
	if trailingDir {
		normalized += "/**"
	}
	if len(normalized) > maxPatternLength {
		return "", fmt.Errorf("pattern is longer than %d bytes", maxPatternLength)
	}
	if isCatchAll(normalized) {
		return "", fmt.Errorf("pattern matches every path and would disable detection")
	}
	if !doublestar.ValidatePattern(normalized) {
		return "", fmt.Errorf("malformed glob pattern")
	}
	return normalized, nil
}

// NewMatcher validates patterns and returns a matcher for them.
func NewMatcher(patterns []string) (Matcher, error) {
	if len(patterns) > maxPatterns {
		return Matcher{}, fmt.Errorf("too many path exclusion patterns: %d exceeds the limit of %d", len(patterns), maxPatterns)
	}
	normalized := make([]string, 0, len(patterns))
	seen := make(map[string]bool, len(patterns))
	for _, pattern := range patterns {
		n, err := NormalizePattern(pattern)
		if err != nil {
			return Matcher{}, fmt.Errorf("invalid path exclusion pattern %q: %w", pattern, err)
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		normalized = append(normalized, n)
	}
	return Matcher{patterns: normalized}, nil
}

// Patterns returns the normalized patterns in matching order.
func (m Matcher) Patterns() []string {
	patterns := make([]string, len(m.patterns))
	copy(patterns, m.patterns)
	return patterns
}

// Excluded reports whether filename matches any exclusion pattern.
func (m Matcher) Excluded(filename string) bool {
	if filename == "" {
		return false
	}
	name := path.Clean(filename)
	for _, pattern := range m.patterns {
		if strings.HasSuffix(pattern, "/**") && name == strings.TrimSuffix(pattern, "/**") {
			continue
		}
		if doublestar.MatchUnvalidated(pattern, name) {
			return true
		}
	}
	return false
}

// Filter returns TODOs whose files are not excluded. With no patterns it
// returns the input unchanged.
func (m Matcher) Filter(todos []types.TODO) []types.TODO {
	if len(m.patterns) == 0 {
		return todos
	}
	filtered := make([]types.TODO, 0, len(todos))
	for _, todo := range todos {
		if !m.Excluded(todo.Filename) {
			filtered = append(filtered, todo)
		}
	}
	return filtered
}

func hasParentSegment(pattern string) bool {
	for _, segment := range strings.Split(pattern, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
}

func hasUnescapedBrace(pattern string) bool {
	escaped := false
	for _, r := range pattern {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if r == '{' || r == '}' {
			return true
		}
	}
	return false
}

func isCatchAll(pattern string) bool {
	switch pattern {
	case "**", "**/*", "**/**":
		return true
	default:
		return false
	}
}
