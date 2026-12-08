package pathfilter

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Suree33/gh-pr-todo/pkg/types"
)

func TestNormalizePattern(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		want    string
		wantErr string
	}{
		{name: "exact file", pattern: "src/main.go", want: "src/main.go"},
		{name: "directory glob", pattern: "vendor/**", want: "vendor/**"},
		{name: "nested glob", pattern: "**/*.generated.go", want: "**/*.generated.go"},
		{name: "leading dot slash normalized", pattern: "./vendor/**", want: "vendor/**"},
		{name: "duplicate slashes normalized", pattern: "docs//examples/**", want: "docs/examples/**"},
		{name: "trailing slash means directory contents", pattern: "docs/examples/", want: "docs/examples/**"},
		{name: "whitespace trimmed", pattern: "  vendor/**  ", want: "vendor/**"},
		{name: "empty", pattern: "", wantErr: "pattern is empty"},
		{name: "whitespace only", pattern: "   ", wantErr: "pattern is empty"},
		{name: "current directory only", pattern: "./", wantErr: "pattern is empty"},
		{name: "NUL byte", pattern: "vendor/\x00/**", wantErr: "NUL byte"},
		{name: "escaped braces are literal", pattern: `docs/\{draft\}.md`, want: `docs/\{draft\}.md`},
		{name: "absolute path", pattern: "/vendor/**", wantErr: "repository-relative"},
		{name: "parent traversal", pattern: "../vendor/**", wantErr: "must not contain '..'"},
		{name: "inner parent traversal", pattern: "docs/../vendor/**", wantErr: "must not contain '..'"},
		{name: "catch all doublestar", pattern: "**", wantErr: "matches every path"},
		{name: "catch all star", pattern: "**/*", wantErr: "matches every path"},
		{name: "catch all repeated doublestar", pattern: "**/**", wantErr: "matches every path"},
		{name: "malformed class", pattern: "vendor/[", wantErr: "malformed glob pattern"},
		{name: "brace alternatives rejected", pattern: "braces/*.{png,svg}", wantErr: "brace alternatives are not supported"},
		{name: "overlong pattern rejected", pattern: strings.Repeat("a", maxPatternLength+1), wantErr: "longer than"},
		{name: "trailing slash expansion limit enforced", pattern: strings.Repeat("a", maxPatternLength-1) + "/", wantErr: "longer than"},
		{name: "trailing slash expansion boundary accepted", pattern: strings.Repeat("a", maxPatternLength-3) + "/", want: strings.Repeat("a", maxPatternLength-3) + "/**"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizePattern(tt.pattern)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("NormalizePattern(%q) error = %v, want containing %q", tt.pattern, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizePattern(%q) unexpected error: %v", tt.pattern, err)
			}
			if got != tt.want {
				t.Fatalf("NormalizePattern(%q) = %q, want %q", tt.pattern, got, tt.want)
			}
		})
	}
}

func TestMatcherExcluded(t *testing.T) {
	matcher, err := NewMatcher([]string{
		"vendor/**",
		"**/*.generated.go",
		"docs/examples/",
		"exact/file.go",
	})
	if err != nil {
		t.Fatalf("NewMatcher() unexpected error: %v", err)
	}

	tests := []struct {
		path string
		want bool
	}{
		{path: "vendor", want: false},
		{path: "vendor/lib.go", want: true},
		{path: "vendor/nested/lib.go", want: true},
		{path: "src/vendor/lib.go", want: false},
		{path: "client.generated.go", want: true},
		{path: "pkg/client.generated.go", want: true},
		{path: "pkg/client.go", want: false},
		{path: "docs/examples/todo.md", want: true},
		{path: "docs/examples/nested/todo.md", want: true},
		{path: "docs/other/todo.md", want: false},
		{path: "exact/file.go", want: true},
		{path: "exact/file.go/child.go", want: false},
		{path: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := matcher.Excluded(tt.path); got != tt.want {
				t.Fatalf("Excluded(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestMatcherFilter(t *testing.T) {
	todos := []types.TODO{
		{Filename: "src/main.go", Line: 2, Comment: "// TODO: keep", Type: "TODO"},
		{Filename: "vendor/lib.go", Line: 3, Comment: "// FIXME: drop", Type: "FIXME"},
		{Filename: "pkg/client.generated.go", Line: 4, Comment: "// BUG: drop", Type: "BUG"},
	}

	t.Run("filters excluded paths", func(t *testing.T) {
		matcher, err := NewMatcher([]string{"vendor/**", "**/*.generated.go"})
		if err != nil {
			t.Fatalf("NewMatcher() unexpected error: %v", err)
		}
		got := matcher.Filter(todos)
		want := todos[:1]
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Filter() = %#v, want %#v", got, want)
		}
	})

	t.Run("no patterns returns input", func(t *testing.T) {
		matcher, err := NewMatcher(nil)
		if err != nil {
			t.Fatalf("NewMatcher(nil) unexpected error: %v", err)
		}
		got := matcher.Filter(todos)
		if !reflect.DeepEqual(got, todos) {
			t.Fatalf("Filter() = %#v, want input %#v", got, todos)
		}
	})
}

func TestNewMatcherAcceptsNormalizedBoundaryPattern(t *testing.T) {
	pattern := strings.Repeat("a", maxPatternLength-3) + "/"
	normalized, err := NormalizePattern(pattern)
	if err != nil {
		t.Fatalf("NormalizePattern() unexpected error: %v", err)
	}
	if _, err := NewMatcher([]string{normalized}); err != nil {
		t.Fatalf("NewMatcher() rejected normalized boundary pattern: %v", err)
	}
}

func TestNewMatcher(t *testing.T) {
	t.Run("duplicate normalized patterns collapse", func(t *testing.T) {
		matcher, err := NewMatcher([]string{"vendor/**", "./vendor/**"})
		if err != nil {
			t.Fatalf("NewMatcher() unexpected error: %v", err)
		}
		if got := matcher.Patterns(); !reflect.DeepEqual(got, []string{"vendor/**"}) {
			t.Fatalf("Patterns() = %v, want [vendor/**]", got)
		}
	})

	t.Run("invalid pattern includes original text", func(t *testing.T) {
		_, err := NewMatcher([]string{"vendor/["})
		if err == nil || !strings.Contains(err.Error(), "vendor/[") {
			t.Fatalf("NewMatcher() error = %v, want original pattern", err)
		}
	})

	t.Run("too many patterns rejected", func(t *testing.T) {
		_, err := NewMatcher(make([]string, maxPatterns+1))
		if err == nil || !strings.Contains(err.Error(), "too many path exclusion patterns") {
			t.Fatalf("NewMatcher() error = %v, want pattern count limit", err)
		}
	})
}
