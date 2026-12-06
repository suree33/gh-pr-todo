package detect

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	diffpkg "github.com/Suree33/gh-pr-todo/internal/diff"
	"github.com/Suree33/gh-pr-todo/pkg/types"
	"github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
)

func TestExtractTODOsFromAddedLines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    string
		expected []types.TODO
	}{
		{
			name: "Basic TODO comment with // style",
			input: `diff --git a/test.go b/test.go
index 1234567..abcdefg 100644
--- a/test.go
+++ b/test.go
@@ -1,3 +1,4 @@
 package main
 
+// TODO: implement this function
 func main() {`,
			expected: []types.TODO{
				{
					Filename: "test.go",
					Line:     3,
					Comment:  "// TODO: implement this function",
					Type:     "TODO",
				},
			},
		},
		{
			name: "Multiple comment formats in an unsupported file (//、#、<!--、;、/*)",
			input: `diff --git a/multi.xyz b/multi.xyz
index 1234567..abcdefg 100644
--- a/multi.xyz
+++ b/multi.xyz
@@ -1,5 +1,10 @@
 package main

+// TODO: Go style comment
+# TODO: Shell style comment  
+<!-- TODO: HTML style comment -->
+; TODO: Assembly style comment
+/* TODO: C style comment
 func main() {`,
			expected: []types.TODO{
				{
					Filename: "multi.xyz",
					Line:     2,
					Comment:  "// TODO: Go style comment",
					Type:     "TODO",
				},
				{
					Filename: "multi.xyz",
					Line:     3,
					Comment:  "# TODO: Shell style comment",
					Type:     "TODO",
				},
				{
					Filename: "multi.xyz",
					Line:     4,
					Comment:  "<!-- TODO: HTML style comment -->",
					Type:     "TODO",
				},
				{
					Filename: "multi.xyz",
					Line:     5,
					Comment:  "; TODO: Assembly style comment",
					Type:     "TODO",
				},
				{
					Filename: "multi.xyz",
					Line:     6,
					Comment:  "/* TODO: C style comment",
					Type:     "TODO",
				},
			},
		},
		{
			name: "All TODO types (TODO、FIXME、HACK、NOTE、XXX、BUG)",
			input: `diff --git a/types.go b/types.go
index 1234567..abcdefg 100644
--- a/types.go
+++ b/types.go
@@ -1,6 +1,12 @@
 package main

+// TODO: implement feature
+// FIXME: fix this bug
+// HACK: temporary workaround
+// NOTE: important information
+// XXX: dangerous code
+// BUG: known issue
 func main() {`,
			expected: []types.TODO{
				{
					Filename: "types.go",
					Line:     2,
					Comment:  "// TODO: implement feature",
					Type:     "TODO",
				},
				{
					Filename: "types.go",
					Line:     3,
					Comment:  "// FIXME: fix this bug",
					Type:     "FIXME",
				},
				{
					Filename: "types.go",
					Line:     4,
					Comment:  "// HACK: temporary workaround",
					Type:     "HACK",
				},
				{
					Filename: "types.go",
					Line:     5,
					Comment:  "// NOTE: important information",
					Type:     "NOTE",
				},
				{
					Filename: "types.go",
					Line:     6,
					Comment:  "// XXX: dangerous code",
					Type:     "XXX",
				},
				{
					Filename: "types.go",
					Line:     7,
					Comment:  "// BUG: known issue",
					Type:     "BUG",
				},
			},
		},
		{
			name: "Case insensitive test",
			input: `diff --git a/case.go b/case.go
index 1234567..abcdefg 100644
--- a/case.go
+++ b/case.go
@@ -1,4 +1,8 @@
 package main

+// todo: lowercase
+// TODO: uppercase
+// Todo: mixed case
+// tOdO: weird case
 func main() {`,
			expected: []types.TODO{
				{
					Filename: "case.go",
					Line:     2,
					Comment:  "// todo: lowercase",
					Type:     "TODO",
				},
				{
					Filename: "case.go",
					Line:     3,
					Comment:  "// TODO: uppercase",
					Type:     "TODO",
				},
				{
					Filename: "case.go",
					Line:     4,
					Comment:  "// Todo: mixed case",
					Type:     "TODO",
				},
				{
					Filename: "case.go",
					Line:     5,
					Comment:  "// tOdO: weird case",
					Type:     "TODO",
				},
			},
		},
		{
			name: "TODO comments without colon",
			input: `diff --git a/nocolon.go b/nocolon.go
index 1234567..abcdefg 100644
--- a/nocolon.go
+++ b/nocolon.go
@@ -1,3 +1,5 @@
 package main

+// TODO implement this
+// FIXME repair the bug
 func main() {`,
			expected: []types.TODO{
				{
					Filename: "nocolon.go",
					Line:     2,
					Comment:  "// TODO implement this",
					Type:     "TODO",
				},
				{
					Filename: "nocolon.go",
					Line:     3,
					Comment:  "// FIXME repair the bug",
					Type:     "FIXME",
				},
			},
		},
		{
			name: "Multiple hunks (line number calculation test)",
			input: `diff --git a/multi_hunk.go b/multi_hunk.go
index 1234567..abcdefg 100644
--- a/multi_hunk.go
+++ b/multi_hunk.go
@@ -5,6 +5,7 @@ func first() {
 }
 
 func second() {
+	// TODO: first hunk
 }
 
@@ -15,6 +16,7 @@ func third() {
 }
 
 func fourth() {
+	// FIXME: second hunk
 }`,
			expected: []types.TODO{
				{
					Filename: "multi_hunk.go",
					Line:     8,
					Comment:  "// TODO: first hunk",
					Type:     "TODO",
				},
				{
					Filename: "multi_hunk.go",
					Line:     19,
					Comment:  "// FIXME: second hunk",
					Type:     "FIXME",
				},
			},
		},
		{
			name: "Multiple files diff",
			input: `diff --git a/file1.go b/file1.go
index 1234567..abcdefg 100644
--- a/file1.go
+++ b/file1.go
@@ -1,3 +1,4 @@
 package main
 
+// TODO: file1 task
 func main() {}
 
diff --git a/file2.go b/file2.go
index 7890123..defghij 100644
--- a/file2.go
+++ b/file2.go
@@ -1,3 +1,4 @@
 package utils
 
+// FIXME: file2 issue
 func helper() {}`,
			expected: []types.TODO{
				{
					Filename: "file1.go",
					Line:     3,
					Comment:  "// TODO: file1 task",
					Type:     "TODO",
				},
				{
					Filename: "file2.go",
					Line:     3,
					Comment:  "// FIXME: file2 issue",
					Type:     "FIXME",
				},
			},
		},
		{
			name:     "Empty diff",
			input:    "",
			expected: nil,
		},
		{
			name: "Diff with no TODO comments",
			input: `diff --git a/no_todo.go b/no_todo.go
index 1234567..abcdefg 100644
--- a/no_todo.go
+++ b/no_todo.go
@@ -1,3 +1,4 @@
 package main

+// regular comment
 func main() {}`,
			expected: nil,
		},
		{
			name: "TODO comment in deleted lines (ignored)",
			input: `diff --git a/deleted.go b/deleted.go
index 1234567..abcdefg 100644
--- a/deleted.go
+++ b/deleted.go
@@ -1,4 +1,3 @@
 package main

-// TODO: this will be ignored
 func main() {}`,
			expected: nil,
		},
		{
			name: "TODO comment in unchanged lines (ignored)",
			input: `diff --git a/unchanged.go b/unchanged.go
index 1234567..abcdefg 100644
--- a/unchanged.go
+++ b/unchanged.go
@@ -1,4 +1,4 @@
 package main

 // TODO: this will be ignored
+var x = 1
 func main() {}`,
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractTODOs(diffpkg.Parse(tt.input), nil, defaultTypesForPathTest)
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("ExtractTODOs() = %+v, expected %+v", result, tt.expected)
			}
		})
	}
}

func TestExtractTODOsWithContents(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		diff     string
		files    map[string][]byte
		expected []types.TODO
	}{
		{
			name: "Go TODO comment via Tree-sitter",
			diff: `diff --git a/main.go b/main.go
index 1234567..abcdefg 100644
--- a/main.go
+++ b/main.go
@@ -1,3 +1,4 @@
 package main
 
+// TODO: implement this function
 func main() {}`,
			files: map[string][]byte{
				"main.go": []byte("package main\n\n// TODO: implement this function\nfunc main() {}\n"),
			},
			expected: []types.TODO{
				{Filename: "main.go", Line: 3, Comment: "// TODO: implement this function", Type: "TODO"},
			},
		},
		{
			name: "Python FIXME comment via Tree-sitter",
			diff: `diff --git a/app.py b/app.py
index 1234567..abcdefg 100644
--- a/app.py
+++ b/app.py
@@ -1,3 +1,4 @@
 import os
 
+# FIXME: handle edge case
 def main():`,
			files: map[string][]byte{
				"app.py": []byte("import os\n\n# FIXME: handle edge case\ndef main():\n"),
			},
			expected: []types.TODO{
				{Filename: "app.py", Line: 3, Comment: "# FIXME: handle edge case", Type: "FIXME"},
			},
		},
		{
			name: "Block comment with TODO on opener and NOTE on continuation",
			diff: `diff --git a/main.go b/main.go
index 1234567..abcdefg 100644
--- a/main.go
+++ b/main.go
@@ -1,3 +1,6 @@
 package main
 
+/* TODO: first task
+ * NOTE: second note
+ */
 func main() {}`,
			files: map[string][]byte{
				"main.go": []byte("package main\n\n/* TODO: first task\n * NOTE: second note\n */\nfunc main() {}\n"),
			},
			expected: []types.TODO{
				{Filename: "main.go", Line: 3, Comment: "/* TODO: first task", Type: "TODO"},
				{Filename: "main.go", Line: 4, Comment: "* NOTE: second note", Type: "NOTE"},
			},
		},
		{
			name: "Unchanged TODO comment in existing block is ignored",
			diff: `diff --git a/main.go b/main.go
index 1234567..abcdefg 100644
--- a/main.go
+++ b/main.go
@@ -1,4 +1,5 @@
 package main
 
 // TODO: existing todo
+var x = 1
 func main() {}`,
			files: map[string][]byte{
				"main.go": []byte("package main\n\n// TODO: existing todo\nvar x = 1\nfunc main() {}\n"),
			},
			expected: nil,
		},
		{
			name: "Unsupported file falls back to regex",
			diff: `diff --git a/config.xyz b/config.xyz
index 1234567..abcdefg 100644
--- a/config.xyz
+++ b/config.xyz
@@ -1,3 +1,4 @@
 setting1=value
 
+# TODO: add more settings
 setting2=value`,
			files: map[string][]byte{
				"config.xyz": []byte("setting1=value\n\n# TODO: add more settings\nsetting2=value\n"),
			},
			expected: []types.TODO{
				{Filename: "config.xyz", Line: 3, Comment: "# TODO: add more settings", Type: "TODO"},
			},
		},
		{
			name: "Multiple files mixed (Go Tree-sitter + unknown regex fallback)",
			diff: `diff --git a/main.go b/main.go
index 1234567..abcdefg 100644
--- a/main.go
+++ b/main.go
@@ -1,3 +1,4 @@
 package main
 
+// HACK: workaround
 func main() {}

diff --git a/config.xyz b/config.xyz
index 7890123..defghij 100644
--- a/config.xyz
+++ b/config.xyz
@@ -1,2 +1,3 @@
 hello
+// BUG: known issue
 world`,
			files: map[string][]byte{
				"main.go":    []byte("package main\n\n// HACK: workaround\nfunc main() {}\n"),
				"config.xyz": []byte("hello\n// BUG: known issue\nworld\n"),
			},
			expected: []types.TODO{
				{Filename: "main.go", Line: 3, Comment: "// HACK: workaround", Type: "HACK"},
				{Filename: "config.xyz", Line: 2, Comment: "// BUG: known issue", Type: "BUG"},
			},
		},
		{
			name: "HTML comment detected in Markdown is ignored (not real code comment)",
			diff: `diff --git a/README.md b/README.md
index 1234567..abcdefg 100644
--- a/README.md
+++ b/README.md
@@ -1,3 +1,7 @@
 # Title
 
+` + "```go" + `
+// TODO: inside code block
+` + "```" + `
+
 Some text`,
			files: map[string][]byte{
				"README.md": []byte("# Title\n\n```go\n// TODO: inside code block\n```\n\nSome text\n"),
			},
			expected: nil,
		},
		{
			name:     "Empty diff with contents",
			diff:     "",
			files:    map[string][]byte{},
			expected: nil,
		},
		{
			name: "File in diff but not in contents (falls back to diff regex)",
			diff: `diff --git a/missing.go b/missing.go
index 1234567..abcdefg 100644
--- a/missing.go
+++ b/missing.go
@@ -1,3 +1,4 @@
 package main
 
+// TODO: missing file
 func main() {}`,
			files: map[string][]byte{},
			expected: []types.TODO{
				{Filename: "missing.go", Line: 3, Comment: "// TODO: missing file", Type: "TODO"},
			},
		},
		{
			name: "Missing file falls back to diff regex while fetched file uses contents",
			diff: singleFileAddedDiff("present.go", "// TODO: present file\n") +
				singleFileAddedDiff("missing.go", "// FIXME: missing file\n"),
			files: map[string][]byte{
				"present.go": []byte("// TODO: present file\n"),
			},
			expected: []types.TODO{
				{Filename: "present.go", Line: 1, Comment: "// TODO: present file", Type: "TODO"},
				{Filename: "missing.go", Line: 1, Comment: "// FIXME: missing file", Type: "FIXME"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractTODOs(diffpkg.Parse(tt.diff), tt.files, defaultTypesForPathTest)
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("ExtractTODOs() = %+v, expected %+v", result, tt.expected)
			}
		})
	}
}

func TestExtractTODOsFallsBackWhenTreeSitterCannotParse(t *testing.T) {
	t.Parallel()
	// A grammar with no runtime tables is detected by extension but rejected by
	// the parser, which is how an incompatible or broken grammar surfaces.
	grammars.Register(grammars.LangEntry{
		Name:       "gh-pr-todo-unparseable",
		Extensions: []string{".ghprtodo-unparseable"},
		Language:   func() *gotreesitter.Language { return &gotreesitter.Language{} },
	})
	const path = "notes.ghprtodo-unparseable"
	content := "// TODO: parse me\n"

	result := ExtractTODOs(diffpkg.Parse(singleFileAddedDiff(path, content)), map[string][]byte{path: []byte(content)}, defaultTypesForPathTest)

	expected := []types.TODO{{Filename: path, Line: 1, Comment: "// TODO: parse me", Type: "TODO"}}
	if !reflect.DeepEqual(result, expected) {
		t.Errorf("ExtractTODOs() = %+v, expected %+v", result, expected)
	}
}

func singleFileAddedDiff(path, content string) string {
	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	var diffText strings.Builder
	fmt.Fprintf(&diffText, "diff --git a/%s b/%s\n--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", path, path, path, len(lines))
	for _, line := range lines {
		diffText.WriteByte('+')
		diffText.WriteString(line)
		diffText.WriteByte('\n')
	}
	return diffText.String()
}

func TestExtractTODOsTreeSitterCommentBodies(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		path     string
		content  string
		expected []types.TODO
	}{
		{
			name: "Go block comment continuation",
			path: "main.go",
			content: "package main\n" +
				"/*\n" +
				" * TODO: continuation task\n" +
				" */\n" +
				"func main() {}\n",
			expected: []types.TODO{
				{Filename: "main.go", Line: 3, Comment: "* TODO: continuation task", Type: "TODO"},
			},
		},
		{
			name: "Go string literal is not a comment",
			path: "main.go",
			content: "package main\n" +
				"const text = \"TODO: not a comment\"\n" +
				"func main() {}\n",
			expected: nil,
		},
		{
			name: "Lua line inline and long block comments",
			path: "script.lua",
			content: "-- TODO: line task\n" +
				"--[[\n" +
				"FIXME: block continuation\n" +
				"]]\n" +
				"local x = 1 -- NOTE: inline task\n",
			expected: []types.TODO{
				{Filename: "script.lua", Line: 1, Comment: "-- TODO: line task", Type: "TODO"},
				{Filename: "script.lua", Line: 3, Comment: "FIXME: block continuation", Type: "FIXME"},
				{Filename: "script.lua", Line: 5, Comment: "-- NOTE: inline task", Type: "NOTE"},
			},
		},
		{
			name: "SQL line and block comments",
			path: "query.sql",
			content: "-- TODO: line task\n" +
				"/*\n" +
				" * FIXME: decorated continuation\n" +
				"HACK: bare continuation\n" +
				"*/\n" +
				"select 1;\n",
			expected: []types.TODO{
				{Filename: "query.sql", Line: 1, Comment: "-- TODO: line task", Type: "TODO"},
				{Filename: "query.sql", Line: 3, Comment: "* FIXME: decorated continuation", Type: "FIXME"},
				{Filename: "query.sql", Line: 4, Comment: "HACK: bare continuation", Type: "HACK"},
			},
		},
		{
			name: "Haskell line and block comments",
			path: "Main.hs",
			content: "-- TODO: line task\n" +
				"{-\n" +
				"FIXME: block continuation\n" +
				"-}\n" +
				"main = pure ()\n",
			expected: []types.TODO{
				{Filename: "Main.hs", Line: 1, Comment: "-- TODO: line task", Type: "TODO"},
				{Filename: "Main.hs", Line: 3, Comment: "FIXME: block continuation", Type: "FIXME"},
			},
		},
		{
			name: "MATLAB line and block comments",
			path: "analysis.m",
			content: "% TODO: line task\n" +
				"%{\n" +
				"FIXME: block continuation\n" +
				"%}\n" +
				"x = 1;\n",
			expected: []types.TODO{
				{Filename: "analysis.m", Line: 1, Comment: "% TODO: line task", Type: "TODO"},
				{Filename: "analysis.m", Line: 3, Comment: "FIXME: block continuation", Type: "FIXME"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diffText := singleFileAddedDiff(tt.path, tt.content)
			files := map[string][]byte{tt.path: []byte(tt.content)}
			got := ExtractTODOs(diffpkg.Parse(diffText), files, defaultTypesForPathTest)
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("ExtractTODOs() = %#v, expected %#v", got, tt.expected)
			}
		})
	}
}

func TestExtractTODOsTreeSitterDetectsCustomTypeOnContinuation(t *testing.T) {
	t.Parallel()
	content := "package main\n" +
		"/*\n" +
		" * SECURITY: custom continuation\n" +
		" */\n" +
		"func main() {}\n"
	diffText := singleFileAddedDiff("main.go", content)
	files := map[string][]byte{"main.go": []byte(content)}
	got := ExtractTODOs(diffpkg.Parse(diffText), files, []string{"TODO", "SECURITY"})
	want := []types.TODO{{Filename: "main.go", Line: 3, Comment: "* SECURITY: custom continuation", Type: "SECURITY"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractTODOs() = %#v, expected %#v", got, want)
	}
}

func TestExtractTODOsFallbackDetectsBlockContinuationLines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		path      string
		content   string
		todoTypes []string
		expected  []types.TODO
	}{
		{
			name: "Go decorated continuation",
			path: "main.go",
			content: "package main\n" +
				"/*\n" +
				" * TODO: continuation task\n" +
				" */\n" +
				"func main() {}\n",
			todoTypes: defaultTypesForPathTest,
			expected: []types.TODO{
				{Filename: "main.go", Line: 3, Comment: "* TODO: continuation task", Type: "TODO"},
			},
		},
		{
			name: "Lua line and long block comments",
			path: "script.lua",
			content: "-- TODO: line task\n" +
				"--[[ FIXME: block task ]]\n",
			todoTypes: defaultTypesForPathTest,
			expected: []types.TODO{
				{Filename: "script.lua", Line: 1, Comment: "-- TODO: line task", Type: "TODO"},
				{Filename: "script.lua", Line: 2, Comment: "--[[ FIXME: block task ]]", Type: "FIXME"},
			},
		},
		{
			name: "SQL line and inline block comments",
			path: "query.sql",
			content: "-- TODO: line task\n" +
				"/* FIXME: block task */\n",
			todoTypes: defaultTypesForPathTest,
			expected: []types.TODO{
				{Filename: "query.sql", Line: 1, Comment: "-- TODO: line task", Type: "TODO"},
				{Filename: "query.sql", Line: 2, Comment: "/* FIXME: block task */", Type: "FIXME"},
			},
		},
		{
			name: "Haskell line and inline block comments",
			path: "Main.hs",
			content: "-- TODO: line task\n" +
				"{- FIXME: block task -}\n",
			todoTypes: defaultTypesForPathTest,
			expected: []types.TODO{
				{Filename: "Main.hs", Line: 1, Comment: "-- TODO: line task", Type: "TODO"},
				{Filename: "Main.hs", Line: 2, Comment: "{- FIXME: block task -}", Type: "FIXME"},
			},
		},
		{
			name: "MATLAB line and inline block comments",
			path: "analysis.m",
			content: "% TODO: line task\n" +
				"%{ FIXME: block task %}\n",
			todoTypes: defaultTypesForPathTest,
			expected: []types.TODO{
				{Filename: "analysis.m", Line: 1, Comment: "% TODO: line task", Type: "TODO"},
				{Filename: "analysis.m", Line: 2, Comment: "%{ FIXME: block task %}", Type: "FIXME"},
			},
		},
		{
			name: "Lua bare continuation is not safe in regex fallback",
			path: "script.lua",
			content: "--[[\n" +
				"FIXME: block continuation\n" +
				"]]\n",
			todoTypes: defaultTypesForPathTest,
			expected:  nil,
		},
		{
			name: "SQL decorated continuation",
			path: "query.sql",
			content: "/*\n" +
				" * FIXME: block continuation\n" +
				"*/\n",
			todoTypes: defaultTypesForPathTest,
			expected: []types.TODO{
				{Filename: "query.sql", Line: 2, Comment: "* FIXME: block continuation", Type: "FIXME"},
			},
		},
		{
			name: "Haskell bare continuation is not safe in regex fallback",
			path: "Main.hs",
			content: "{-\n" +
				"FIXME: block continuation\n" +
				"-}\n",
			todoTypes: defaultTypesForPathTest,
			expected:  nil,
		},
		{
			name: "MATLAB bare continuation is not safe in regex fallback",
			path: "analysis.m",
			content: "%{\n" +
				"FIXME: block continuation\n" +
				"%}\n",
			todoTypes: defaultTypesForPathTest,
			expected:  nil,
		},
		{
			name:      "plain text marker is not a comment",
			path:      "main.go",
			content:   "TODO: plain text\n",
			todoTypes: defaultTypesForPathTest,
			expected:  nil,
		},
		{
			name: "custom marker continuation",
			path: "main.go",
			content: "package main\n" +
				"/*\n" +
				" * SECURITY: custom continuation\n" +
				" */\n" +
				"func main() {}\n",
			todoTypes: []string{"TODO", "SECURITY"},
			expected: []types.TODO{
				{Filename: "main.go", Line: 3, Comment: "* SECURITY: custom continuation", Type: "SECURITY"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diffText := singleFileAddedDiff(tt.path, tt.content)
			got := ExtractTODOs(diffpkg.Parse(diffText), nil, tt.todoTypes)
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("ExtractTODOs() = %#v, expected %#v", got, tt.expected)
			}
		})
	}
}

func TestTodoRegex(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    string
		matches  bool
		todoType string
	}{
		{"Go style comment", "// TODO: implement this", true, "TODO"},
		{"Python style comment", "# FIXME: fix this bug", true, "FIXME"},
		{"HTML comment", "<!-- HACK: temporary fix -->", true, "HACK"},
		{"Assembly comment", "; NOTE: important info", true, "NOTE"},
		{"C style comment", "/* XXX: dangerous code", true, "XXX"},
		{"Bug comment", "// BUG: known issue", true, "BUG"},
		{"Lowercase todo", "// todo: case insensitive", true, "todo"},
		{"Mixed case", "// Todo: mixed case", true, "Todo"},
		{"No colon", "// TODO implement feature", true, "TODO"},
		{"Comma delimiter", "// TODO, implement feature", true, "TODO"},
		{"Paren delimiter", "// BUG) temporary workaround", true, "BUG"},
		{"Multiple spaces", "//    TODO:     spaced out", true, "TODO"},
		{"Tab indented", "\t// TODO: indented with tab", true, "TODO"},
		{"Not a todo", "// regular comment", false, ""},
		{"Empty line", "", false, ""},
	}

	re := compileMarkerRegex([]string{"TODO", "FIXME", "HACK", "NOTE", "XXX", "BUG"})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			normalized := normalizeCommentLines(tt.input, genericCommentSyntax)
			matches := re.FindStringSubmatch(normalized[0])
			if tt.matches {
				if len(matches) < 2 {
					t.Errorf("Expected regex to match %q, but it didn't", tt.input)
					return
				}
				if matches[2] != tt.todoType {
					t.Errorf("Expected todo type %q, got %q", tt.todoType, matches[2])
				}
			} else {
				if len(matches) > 0 {
					t.Errorf("Expected regex not to match %q, but it matched", tt.input)
				}
			}
		})
	}
}

func TestCompileTODORegexTypeBoundaries(t *testing.T) {
	t.Parallel()
	t.Run("prefers longer type names", func(t *testing.T) {
		re := compileMarkerRegex([]string{"TODO", "TODO2"})
		matches := re.FindStringSubmatch("TODO2: longer marker")
		if len(matches) < 3 {
			t.Fatalf("expected TODO2 marker to match")
		}
		if matches[2] != "TODO2" {
			t.Fatalf("marker = %q, expected TODO2", matches[2])
		}
	})

	t.Run("does not match unconfigured prefixed marker", func(t *testing.T) {
		re := compileMarkerRegex([]string{"TODO"})
		if matches := re.FindStringSubmatch("TODO2: longer marker"); len(matches) > 0 {
			t.Fatalf("expected no match, got %v", matches)
		}
	})

	t.Run("empty type list matches nothing", func(t *testing.T) {
		re := compileMarkerRegex(nil)
		if matches := re.FindStringSubmatch("TODO: regular marker"); len(matches) > 0 {
			t.Fatalf("expected no match, got %v", matches)
		}
	})
}

func TestExtractTODOsDetectsCustomType(t *testing.T) {
	t.Parallel()
	diff := "diff --git a/security.go b/security.go\n" +
		"index 1234567..abcdefg 100644\n" +
		"--- a/security.go\n" +
		"+++ b/security.go\n" +
		"@@ -1,3 +1,4 @@\n" +
		" package main\n" +
		" \n" +
		"+// SECURITY: review token handling\n" +
		" func main() {}"

	result := ExtractTODOs(diffpkg.Parse(diff), nil, []string{"TODO", "SECURITY"})
	expected := []types.TODO{
		{
			Filename: "security.go",
			Line:     3,
			Comment:  "// SECURITY: review token handling",
			Type:     "SECURITY",
		},
	}
	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("ExtractTODOs() = %+v, expected %+v", result, expected)
	}
}

func TestExtractTODOsHandlesAddedHeaderPrefix(t *testing.T) {
	t.Parallel()
	diff := `diff --git a/config.xyz b/config.xyz
--- a/config.xyz
+++ b/config.xyz
@@ -0,0 +1 @@
+++ b/foo; // TODO: candidate`
	want := []types.TODO{{
		Filename: "config.xyz",
		Line:     1,
		Comment:  "// TODO: candidate",
		Type:     "TODO",
	}}

	got := ExtractTODOs(diffpkg.Parse(diff), nil, []string{"TODO"})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractTODOs() = %+v, expected %+v", got, want)
	}

	got = ExtractTODOs(diffpkg.Parse(diff), map[string][]byte{}, []string{"TODO"})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractTODOs() = %+v, expected %+v", got, want)
	}
}

func TestMatchPrefilterLine(t *testing.T) {
	t.Parallel()
	re := compileMarkerRegex([]string{"TODO"})
	tests := []struct {
		name   string
		line   string
		syntax commentSyntax
		want   bool
	}{
		{name: "explicit comment opener", line: "// TODO: task", syntax: cLineBlockCommentSyntax, want: true},
		{name: "bare continuation in block comment language", line: "TODO: task", syntax: luaCommentSyntax, want: true},
		{name: "bare line in line comment language", line: "TODO: task", syntax: hashCommentSyntax, want: false},
		{name: "non-marker line", line: "done already", syntax: cLineBlockCommentSyntax, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := matchPrefilterLine(tt.line, tt.syntax, re); got != tt.want {
				t.Errorf("matchPrefilterLine() = %v, expected %v", got, tt.want)
			}
		})
	}
}

func TestExtractPathsRequiringContents(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		diff      string
		todoTypes []string
		expected  []string
	}{
		{
			name: "no configured marker on added lines and ignores diff header",
			diff: `diff --git a/main# TODO.go b/main# TODO.go
--- a/main# TODO.go
+++ b/main# TODO.go
@@ -1,1 +1,2 @@
 package main
+var value = 1`,
			todoTypes: defaultTypesForPathTest,
		},
		{
			name: "unsupported file with configured marker",
			diff: `diff --git a/config.xyz b/config.xyz
--- a/config.xyz
+++ b/config.xyz
@@ -1,1 +1,2 @@
 setting: value
+# TODO: update setting`,
			todoTypes: defaultTypesForPathTest,
		},
		{
			name: "supported file with configured marker",
			diff: `diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -1,1 +1,2 @@
 package main
+// TODO: implement`,
			todoTypes: defaultTypesForPathTest,
			expected:  []string{"main.go"},
		},
		{
			name: "supported file with marker only on block continuation",
			diff: `diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -1,1 +1,4 @@
 package main
+/*
+ * TODO: implement
+ */`,
			todoTypes: defaultTypesForPathTest,
			expected:  []string{"main.go"},
		},
		{
			name: "supported file with bare block continuation prefilter",
			diff: `diff --git a/script.lua b/script.lua
--- a/script.lua
+++ b/script.lua
@@ -1,1 +1,4 @@
 local x = 1
+--[[
+FIXME: implement
+]]`,
			todoTypes: defaultTypesForPathTest,
			expected:  []string{"script.lua"},
		},
		{
			name: "added source line beginning with diff header prefix",
			diff: `diff --git a/main.cpp b/main.cpp
--- a/main.cpp
+++ b/main.cpp
@@ -0,0 +1 @@
+++ b/foo; // TODO: candidate`,
			todoTypes: defaultTypesForPathTest,
			expected:  []string{"main.cpp"},
		},
		{
			name: "custom marker",
			diff: `diff --git a/security.go b/security.go
--- a/security.go
+++ b/security.go
@@ -1,1 +1,2 @@
 package security
+// SECURITY: review`,
			todoTypes: []string{"TODO", "SECURITY"},
			expected:  []string{"security.go"},
		},
		{
			name: "duplicate path is returned once",
			diff: `diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -1,1 +1,2 @@
 package main
+// TODO: first
diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -3,1 +4,2 @@
 func main() {}
+// TODO: second`,
			todoTypes: defaultTypesForPathTest,
			expected:  []string{"main.go"},
		},
		{
			name: "quoted UTF-8 path with supported language",
			diff: "diff --git \"a/docs/\\346\\227\\245\\346\\234\\254\\350\\252\\236.go\" \"b/docs/\\346\\227\\245\\346\\234\\254\\350\\252\\236.go\"\n" +
				"--- /dev/null\n" +
				"+++ \"b/docs/\\346\\227\\245\\346\\234\\254\\350\\252\\236.go\"\n" +
				"@@ -0,0 +1,2 @@\n" +
				"+package docs\n" +
				"+// TODO: quoted go file\n",
			todoTypes: defaultTypesForPathTest,
			expected:  []string{"docs/日本語.go"},
		},
		{
			name: "quoted path with space and trailing tab",
			diff: "diff --git \"a/docs/\\346\\227\\245\\346\\234\\254\\350\\252\\236 file.go\" \"b/docs/\\346\\227\\245\\346\\234\\254\\350\\252\\236 file.go\"\n" +
				"--- /dev/null\n" +
				"+++ \"b/docs/\\346\\227\\245\\346\\234\\254\\350\\252\\236 file.go\"\t\n" +
				"@@ -0,0 +1,2 @@\n" +
				"+package docs\n" +
				"+// TODO: quoted with space\n",
			todoTypes: defaultTypesForPathTest,
			expected:  []string{"docs/日本語 file.go"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := PathsRequiringContents(diffpkg.Parse(tt.diff), tt.todoTypes)
			if !reflect.DeepEqual(got, tt.expected) {
				t.Fatalf("ExtractPathsRequiringContents() = %v, expected %v", got, tt.expected)
			}
		})
	}
}

func TestQuotedDiffPaths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name               string
		diff               string
		files              map[string][]byte
		wantAddedLineTODOs []types.TODO
		wantWithContents   []types.TODO
	}{
		{
			name: "git core.quotePath=true UTF-8 path",
			diff: "diff --git \"a/\\346\\227\\245\\346\\234\\254\\350\\252\\236.txt\" \"b/\\346\\227\\245\\346\\234\\254\\350\\252\\236.txt\"\n" +
				"new file mode 100644\n" +
				"index 0000000..ef12765\n" +
				"--- /dev/null\n" +
				"+++ \"b/\\346\\227\\245\\346\\234\\254\\350\\252\\236.txt\"\n" +
				"@@ -0,0 +1 @@\n" +
				"+# TODO: quoted path repro\n",
			files: map[string][]byte{},
			wantAddedLineTODOs: []types.TODO{
				{Filename: "日本語.txt", Line: 1, Comment: "# TODO: quoted path repro", Type: "TODO"},
			},
			wantWithContents: []types.TODO{
				{Filename: "日本語.txt", Line: 1, Comment: "# TODO: quoted path repro", Type: "TODO"},
			},
		},
		{
			name: "git core.quotePath=false UTF-8 path",
			diff: "diff --git a/日本語.txt b/日本語.txt\n" +
				"new file mode 100644\n" +
				"index 0000000..ef12765\n" +
				"--- /dev/null\n" +
				"+++ b/日本語.txt\n" +
				"@@ -0,0 +1 @@\n" +
				"+# TODO: unquoted path repro\n",
			files: map[string][]byte{},
			wantAddedLineTODOs: []types.TODO{
				{Filename: "日本語.txt", Line: 1, Comment: "# TODO: unquoted path repro", Type: "TODO"},
			},
			wantWithContents: []types.TODO{
				{Filename: "日本語.txt", Line: 1, Comment: "# TODO: unquoted path repro", Type: "TODO"},
			},
		},
		{
			name: "quoted path after normal path keeps file boundaries separate",
			diff: "diff --git a/normal.go b/normal.go\n" +
				"index 1234567..abcdefg 100644\n" +
				"--- a/normal.go\n" +
				"+++ b/normal.go\n" +
				"@@ -1,2 +1,3 @@\n" +
				" package main\n" +
				"+// TODO: normal file\n" +
				" func main() {}\n" +
				"diff --git \"a/\\346\\227\\245\\346\\234\\254\\350\\252\\236.go\" \"b/\\346\\227\\245\\346\\234\\254\\350\\252\\236.go\"\n" +
				"new file mode 100644\n" +
				"index 0000000..abcdefg\n" +
				"--- /dev/null\n" +
				"+++ \"b/\\346\\227\\245\\346\\234\\254\\350\\252\\236.go\"\n" +
				"@@ -0,0 +1,2 @@\n" +
				"+package main\n" +
				"+// FIXME: quoted go file\n",
			files: map[string][]byte{
				"normal.go": []byte("package main\n// TODO: normal file\nfunc main() {}\n"),
				"日本語.go":    []byte("package main\n// FIXME: quoted go file\n"),
			},
			wantAddedLineTODOs: []types.TODO{
				{Filename: "normal.go", Line: 2, Comment: "// TODO: normal file", Type: "TODO"},
				{Filename: "日本語.go", Line: 2, Comment: "// FIXME: quoted go file", Type: "FIXME"},
			},
			wantWithContents: []types.TODO{
				{Filename: "normal.go", Line: 2, Comment: "// TODO: normal file", Type: "TODO"},
				{Filename: "日本語.go", Line: 2, Comment: "// FIXME: quoted go file", Type: "FIXME"},
			},
		},
		{
			name: "quoted path with escaped quote backslash and tab",
			diff: "diff --git \"a/dir/a\\\"b\\\\c\\td.go\" \"b/dir/a\\\"b\\\\c\\td.go\"\n" +
				"new file mode 100644\n" +
				"--- /dev/null\n" +
				"+++ \"b/dir/a\\\"b\\\\c\\td.go\"\n" +
				"@@ -0,0 +1,2 @@\n" +
				"+package dir\n" +
				"+// TODO: escaped chars\n",
			files: map[string][]byte{
				"dir/a\"b\\c\td.go": []byte("package dir\n// TODO: escaped chars\n"),
			},
			wantAddedLineTODOs: []types.TODO{
				{Filename: "dir/a\"b\\c\td.go", Line: 2, Comment: "// TODO: escaped chars", Type: "TODO"},
			},
			wantWithContents: []types.TODO{
				{Filename: "dir/a\"b\\c\td.go", Line: 2, Comment: "// TODO: escaped chars", Type: "TODO"},
			},
		},
		{
			name: "unquoted and quoted paths with spaces and trailing tab",
			diff: "diff --git a/a b.go b/a b.go\n" +
				"--- /dev/null\n" +
				"+++ b/a b.go\t\n" +
				"@@ -0,0 +1,2 @@\n" +
				"+package main\n" +
				"+// TODO: space path\n" +
				"diff --git \"a/\\346\\227\\245\\346\\234\\254\\350\\252\\236 file.go\" \"b/\\346\\227\\245\\346\\234\\254\\350\\252\\236 file.go\"\n" +
				"--- /dev/null\n" +
				"+++ \"b/\\346\\227\\245\\346\\234\\254\\350\\252\\236 file.go\"\t\n" +
				"@@ -0,0 +1,2 @@\n" +
				"+package main\n" +
				"+// HACK: quoted space path\n",
			files: map[string][]byte{
				"a b.go":      []byte("package main\n// TODO: space path\n"),
				"日本語 file.go": []byte("package main\n// HACK: quoted space path\n"),
			},
			wantAddedLineTODOs: []types.TODO{
				{Filename: "a b.go", Line: 2, Comment: "// TODO: space path", Type: "TODO"},
				{Filename: "日本語 file.go", Line: 2, Comment: "// HACK: quoted space path", Type: "HACK"},
			},
			wantWithContents: []types.TODO{
				{Filename: "a b.go", Line: 2, Comment: "// TODO: space path", Type: "TODO"},
				{Filename: "日本語 file.go", Line: 2, Comment: "// HACK: quoted space path", Type: "HACK"},
			},
		},
		{
			name: "added line starting with quoted header prefix stays in hunk",
			diff: "diff --git a/notes.txt b/notes.txt\n" +
				"--- /dev/null\n" +
				"+++ b/notes.txt\n" +
				"@@ -0,0 +1 @@\n" +
				"+++ \"b/fake.txt\" # TODO: literal line\n",
			files: map[string][]byte{},
			wantAddedLineTODOs: []types.TODO{
				{Filename: "notes.txt", Line: 1, Comment: "# TODO: literal line", Type: "TODO"},
			},
			wantWithContents: []types.TODO{
				{Filename: "notes.txt", Line: 1, Comment: "# TODO: literal line", Type: "TODO"},
			},
		},
		{
			name: "unrecognized header after normal file does not attach ranges to previous file",
			diff: "diff --git a/normal.go b/normal.go\n" +
				"--- a/normal.go\n" +
				"+++ b/normal.go\n" +
				"@@ -1,2 +1,3 @@\n" +
				" package main\n" +
				"+// TODO: normal file\n" +
				" func main() {}\n" +
				"diff --git a/broken b/broken\n" +
				"--- /dev/null\n" +
				"+++ \"b/unterminated\n" +
				"@@ -0,0 +1,2 @@\n" +
				"+line1\n" +
				"+// TODO: ignored\n",
			files: map[string][]byte{
				"normal.go": []byte("package main\n// TODO: normal file\nfunc main() {}\n"),
			},
			wantAddedLineTODOs: []types.TODO{
				{Filename: "normal.go", Line: 2, Comment: "// TODO: normal file", Type: "TODO"},
			},
			wantWithContents: []types.TODO{
				{Filename: "normal.go", Line: 2, Comment: "// TODO: normal file", Type: "TODO"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ExtractTODOs(diffpkg.Parse(tt.diff), nil, defaultTypesForPathTest); !reflect.DeepEqual(got, tt.wantAddedLineTODOs) {
				t.Errorf("ExtractTODOs() = %#v, expected %#v", got, tt.wantAddedLineTODOs)
			}
			if got := ExtractTODOs(diffpkg.Parse(tt.diff), tt.files, defaultTypesForPathTest); !reflect.DeepEqual(got, tt.wantWithContents) {
				t.Errorf("ExtractTODOs() = %#v, expected %#v", got, tt.wantWithContents)
			}
		})
	}
}

var defaultTypesForPathTest = []string{"TODO", "FIXME", "HACK", "NOTE", "XXX", "BUG"}
