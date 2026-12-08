package output

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/Suree33/gh-pr-todo/pkg/types"
)

func captureOutput(t *testing.T, fn func(io.Writer)) string {
	t.Helper()
	buf := &bytes.Buffer{}
	fn(buf)
	return buf.String()
}

func TestPrintTODOs(t *testing.T) {
	t.Parallel()
	todos := []types.TODO{
		{Filename: "a.go", Line: 5, Comment: "// TODO: a", Type: "TODO"},
		{Filename: "a.go", Line: 100, Comment: "// HACK: long line", Type: "HACK"},
		{Filename: "b.go", Line: 20, Comment: "// FIXME: b", Type: "FIXME"},
	}

	tests := []struct {
		name    string
		groupBy Grouping
		want    string
	}{
		{
			name:    "GroupByNone",
			groupBy: GroupingNone,
			want: "* a.go:5\n  // TODO: a\n\n" +
				"* a.go:100\n  // HACK: long line\n\n" +
				"* b.go:20\n  // FIXME: b\n\n",
		},
		{
			name:    "GroupByFile",
			groupBy: GroupingFile,
			want: "* a.go\n" +
				"    5: // TODO: a\n" +
				"  100: // HACK: long line\n" +
				"\n" +
				"* b.go\n" +
				"   20: // FIXME: b\n" +
				"\n",
		},
		{
			name:    "GroupByType",
			groupBy: GroupingType,
			want: "[FIXME]\n" +
				"* b.go:20\n  // FIXME: b\n\n" +
				"[HACK]\n" +
				"* a.go:100\n  // HACK: long line\n\n" +
				"[TODO]\n" +
				"* a.go:5\n  // TODO: a\n\n",
		},
		{
			name:    "unknown groupBy is a no-op",
			groupBy: Grouping("bogus"),
			want:    "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := captureOutput(t, func(w io.Writer) { PrintTODOs(w, todos, tt.groupBy, false) })
			if got != tt.want {
				t.Errorf("output mismatch\n--- want ---\n%s\n--- got ---\n%s", tt.want, got)
			}
		})
	}
}

func TestPrintFileNames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		todos []types.TODO
		want  string
	}{
		{
			name:  "empty",
			todos: nil,
			want:  "",
		},
		{
			name: "deduplicated and sorted",
			todos: []types.TODO{
				{Filename: "b.go", Line: 1},
				{Filename: "a.go", Line: 2},
				{Filename: "b.go", Line: 3},
			},
			want: "a.go\nb.go\n",
		},
		{
			name: "escapes newlines and control characters while keeping UTF-8",
			todos: []types.TODO{
				{Filename: "foo\nbar.go", Line: 1},
				{Filename: "\x1b[31mevil.go", Line: 2},
				{Filename: "docs/日本語.go", Line: 3},
			},
			want: "\\x1b[31mevil.go\ndocs/日本語.go\nfoo\\nbar.go\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := captureOutput(t, func(w io.Writer) { PrintFileNames(w, tt.todos, false) })
			if got != tt.want {
				t.Errorf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestPrintTODOsSanitizesControlCharsInFilenames(t *testing.T) {
	t.Parallel()
	todos := []types.TODO{
		{Filename: "\x1b[31mfoo\nbar.go", Line: 7, Comment: "// TODO: check", Type: "TODO"},
	}

	tests := []struct {
		name    string
		groupBy Grouping
		want    string
	}{
		{
			name:    "GroupByNone",
			groupBy: GroupingNone,
			want:    "* \\x1b[31mfoo\\nbar.go:7\n  // TODO: check\n\n",
		},
		{
			name:    "GroupByFile",
			groupBy: GroupingFile,
			want:    "* \\x1b[31mfoo\\nbar.go\n  7: // TODO: check\n\n",
		},
		{
			name:    "GroupByType",
			groupBy: GroupingType,
			want:    "[TODO]\n* \\x1b[31mfoo\\nbar.go:7\n  // TODO: check\n\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := captureOutput(t, func(w io.Writer) { PrintTODOs(w, todos, tt.groupBy, false) })
			if got != tt.want {
				t.Errorf("output mismatch\n--- want ---\n%q\n--- got ---\n%q", tt.want, got)
			}
		})
	}
}

func TestPrintTODOsSanitizesControlCharsInComments(t *testing.T) {
	t.Parallel()
	todos := []types.TODO{
		{Filename: "x.go", Line: 1, Comment: "// TODO: \x1b[31mred\x1b[0m\t日本語", Type: "TODO"},
	}

	tests := []struct {
		name    string
		groupBy Grouping
		want    string
	}{
		{
			name:    "GroupByNone",
			groupBy: GroupingNone,
			want:    "* x.go:1\n  // TODO: \\x1b[31mred\\x1b[0m\\t日本語\n\n",
		},
		{
			name:    "GroupByFile",
			groupBy: GroupingFile,
			want:    "* x.go\n  1: // TODO: \\x1b[31mred\\x1b[0m\\t日本語\n\n",
		},
		{
			name:    "GroupByType",
			groupBy: GroupingType,
			want:    "[TODO]\n* x.go:1\n  // TODO: \\x1b[31mred\\x1b[0m\\t日本語\n\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := captureOutput(t, func(w io.Writer) { PrintTODOs(w, todos, tt.groupBy, false) })
			if got != tt.want {
				t.Errorf("output mismatch\n--- want ---\n%q\n--- got ---\n%q", tt.want, got)
			}
			if strings.Contains(got, "\x1b") || strings.Contains(got, "\t") {
				t.Errorf("output contains unescaped control characters: %q", got)
			}
		})
	}
}

func TestSanitizeTerminalTextEscapesWorkflowCommandPrefixes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain", in: "plain", want: "plain"},
		{name: "legacy command inside comment", in: "// TODO: run ##[set-output name=x;]yes", want: "// TODO: run #%23[set-output name=x;]yes"},
		{name: "legacy command at line start", in: "##[warning]x", want: "#%23[warning]x"},
		{name: "modern command at line start", in: "::set-output name=x::yes", want: ":%3Aset-output name=x::yes"},
		{name: "modern command after leading spaces", in: "  ::warning::x", want: "  :%3Awarning::x"},
		{name: "modern command inside comment stays unchanged", in: "// TODO: ::set-output name=x::yes", want: "// TODO: ::set-output name=x::yes"},
		{name: "double colon inside text stays unchanged", in: "C++ foo::bar", want: "C++ foo::bar"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := sanitizeTerminalText(tt.in, true); got != tt.want {
				t.Errorf("sanitizeTerminalText(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestPrintFileNamesPreservesWorkflowCommandPrefixesOutsideActions(t *testing.T) {
	t.Parallel()
	todos := []types.TODO{
		{Filename: "docs/##[draft].md", Line: 1},
		{Filename: "::set-output name=x::yes.go", Line: 2},
	}

	want := "::set-output name=x::yes.go\ndocs/##[draft].md\n"
	got := captureOutput(t, func(w io.Writer) { PrintFileNames(w, todos, false) })
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestPrintTODOsEscapesLegacyWorkflowCommandPrefixes(t *testing.T) {
	t.Parallel()
	todos := []types.TODO{
		{Filename: "src/##[set-output].go", Line: 7, Comment: "// TODO: run ##[set-output name=x;]yes", Type: "##[SET-OUTPUT]"},
	}

	tests := []struct {
		name    string
		groupBy Grouping
		want    string
	}{
		{name: "GroupByNone", groupBy: GroupingNone, want: "* src/#%23[set-output].go:7\n  // TODO: run #%23[set-output name=x;]yes\n\n"},
		{name: "GroupByFile", groupBy: GroupingFile, want: "* src/#%23[set-output].go\n  7: // TODO: run #%23[set-output name=x;]yes\n\n"},
		{name: "GroupByType", groupBy: GroupingType, want: "[#%23[SET-OUTPUT]]\n* src/#%23[set-output].go:7\n  // TODO: run #%23[set-output name=x;]yes\n\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := captureOutput(t, func(w io.Writer) { PrintTODOs(w, todos, tt.groupBy, true) })
			if got != tt.want {
				t.Errorf("output mismatch\n--- want ---\n%q\n--- got ---\n%q", tt.want, got)
			}
			if strings.Contains(got, "##[") {
				t.Errorf("output contains a literal legacy workflow command prefix: %q", got)
			}
		})
	}
}

func TestPrintFileNamesEscapesWorkflowCommandPrefixes(t *testing.T) {
	t.Parallel()
	todos := []types.TODO{
		{Filename: "::set-output name=x::yes.go", Line: 1},
		{Filename: "##[set-output].go", Line: 2},
		{Filename: "normal::scope.go", Line: 3},
	}

	want := "#%23[set-output].go\n:%3Aset-output name=x::yes.go\nnormal::scope.go\n"
	got := captureOutput(t, func(w io.Writer) { PrintFileNames(w, todos, true) })
	if got != want {
		t.Errorf("expected %q, got %q", want, got)
	}
	if strings.Contains(got, "##[") {
		t.Errorf("output contains a literal legacy workflow command prefix: %q", got)
	}
}

func TestPrintCount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		todos []types.TODO
		want  string
	}{
		{"zero", nil, "0\n"},
		{"some", []types.TODO{{}, {}, {}}, "3\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := captureOutput(t, func(w io.Writer) { PrintCount(w, tt.todos) })
			if got != tt.want {
				t.Errorf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestSanitizeTerminalControlCharacters(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain text unchanged", in: "TODO: 日本語", want: "TODO: 日本語"},
		{name: "named escapes", in: "\a\b\f\n\r\t\v", want: `\a\b\f\n\r\t\v`},
		{name: "other C0 and DEL as hex", in: "a\x01b\x1bc\x7f", want: `a\x01b\x1bc\x7f`},
		{name: "C1 as unicode escape", in: "a\u0085b\u009bc", want: `a\u0085b\u009bc`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := sanitizeTerminalControlCharacters(tt.in); got != tt.want {
				t.Errorf("sanitizeTerminalControlCharacters(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
