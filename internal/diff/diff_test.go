package diff

import (
	"reflect"
	"strconv"
	"testing"
)

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		diff     string
		expected []File
	}{
		{
			name: "deleted file after modified file does not add spurious ranges",
			diff: `diff --git a/main.go b/main.go
index 1234567..abcdefg 100644
--- a/main.go
+++ b/main.go
@@ -1,3 +1,4 @@
 package main
 
+// TODO: implement
 func main() {}
diff --git a/removed.go b/removed.go
deleted file mode 100644
index abcdefg..0000000
--- a/removed.go
+++ /dev/null
@@ -1,3 +0,0 @@
-package main
-
-func old() {}`,
			expected: []File{
				{
					Path:        "main.go",
					AddedRanges: []LineRange{{Start: 3, End: 3}},
					AddedLines:  []AddedLine{{Number: 3, Text: "// TODO: implement"}},
				},
			},
		},
		{
			name: "multiple deleted files after modified file",
			diff: `diff --git a/main.go b/main.go
index 1234567..abcdefg 100644
--- a/main.go
+++ b/main.go
@@ -1,3 +1,4 @@
 package main
 
+var x = 1
 func main() {}
diff --git a/a.go b/a.go
deleted file mode 100644
index abcdefg..0000000
--- a/a.go
+++ /dev/null
@@ -1,2 +0,0 @@
-package main
-func a() {}
diff --git a/b.go b/b.go
deleted file mode 100644
index abcdefg..0000000
--- a/b.go
+++ /dev/null
@@ -1,2 +0,0 @@
-package main
-func b() {}`,
			expected: []File{
				{
					Path:        "main.go",
					AddedRanges: []LineRange{{Start: 3, End: 3}},
					AddedLines:  []AddedLine{{Number: 3, Text: "var x = 1"}},
				},
			},
		},
		{
			name: "added line that looks like a header is counted normally",
			diff: `diff --git a/main.go b/main.go
index 1234567..abcdefg 100644
--- a/main.go
+++ b/main.go
@@ -1,2 +1,4 @@
 one
+++ not-a-header
+two
 three`,
			expected: []File{
				{
					Path:        "main.go",
					AddedRanges: []LineRange{{Start: 2, End: 3}},
					AddedLines: []AddedLine{
						{Number: 2, Text: "++ not-a-header"},
						{Number: 3, Text: "two"},
					},
				},
			},
		},
		{
			name: "multiple hunks in one file keep separate ranges",
			diff: `diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -1,2 +1,4 @@
 one
+add one
 two
+add two
@@ -10 +10,2 @@
 context
+add three`,
			expected: []File{
				{
					Path: "main.go",
					AddedRanges: []LineRange{
						{Start: 2, End: 2},
						{Start: 4, End: 4},
						{Start: 11, End: 11},
					},
					AddedLines: []AddedLine{
						{Number: 2, Text: "add one"},
						{Number: 4, Text: "add two"},
						{Number: 11, Text: "add three"},
					},
				},
			},
		},
		{
			name:     "empty diff",
			diff:     "",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Parse(tt.diff).Files; !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("Parse() = %+v, expected %+v", got, tt.expected)
			}
		})
	}
}

func TestHunkRegex(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		matches   bool
		startLine int
	}{
		{"basic hunk", "@@ -1,3 +1,4 @@", true, 1},
		{"single line", "@@ -5 +5,2 @@", true, 5},
		{"large line numbers", "@@ -100,50 +150,75 @@", true, 150},
		{"with context", "@@ -10,5 +15,8 @@ func test() {", true, 15},
		{"invalid hunk", "not a hunk header", false, 0},
		{"partial hunk", "@@ -1,3", false, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			matches := hunkRegex.FindStringSubmatch(tt.input)
			if tt.matches {
				if len(matches) < 2 {
					t.Errorf("Expected regex to match %q, but it didn't", tt.input)
					return
				}
				startLine, err := strconv.Atoi(matches[1])
				if err != nil {
					t.Errorf("Failed to parse start line %q: %v", matches[1], err)
					return
				}
				if startLine != tt.startLine {
					t.Errorf("Expected start line %d, got %d", tt.startLine, startLine)
				}
			} else if len(matches) > 0 {
				t.Errorf("Expected regex not to match %q, but it matched", tt.input)
			}
		})
	}
}

func TestParseQuotedPaths(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		diff     string
		expected []File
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
			expected: []File{{
				Path:        "日本語.txt",
				AddedRanges: []LineRange{{Start: 1, End: 1}},
				AddedLines:  []AddedLine{{Number: 1, Text: "# TODO: quoted path repro"}},
			}},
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
			expected: []File{{
				Path:        "日本語.txt",
				AddedRanges: []LineRange{{Start: 1, End: 1}},
				AddedLines:  []AddedLine{{Number: 1, Text: "# TODO: unquoted path repro"}},
			}},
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
			expected: []File{
				{
					Path:        "normal.go",
					AddedRanges: []LineRange{{Start: 2, End: 2}},
					AddedLines:  []AddedLine{{Number: 2, Text: "// TODO: normal file"}},
				},
				{
					Path:        "日本語.go",
					AddedRanges: []LineRange{{Start: 1, End: 2}},
					AddedLines: []AddedLine{
						{Number: 1, Text: "package main"},
						{Number: 2, Text: "// FIXME: quoted go file"},
					},
				},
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
			expected: []File{{
				Path:        "dir/a\"b\\c\td.go",
				AddedRanges: []LineRange{{Start: 1, End: 2}},
				AddedLines: []AddedLine{
					{Number: 1, Text: "package dir"},
					{Number: 2, Text: "// TODO: escaped chars"},
				},
			}},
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
			expected: []File{
				{
					Path:        "a b.go",
					AddedRanges: []LineRange{{Start: 1, End: 2}},
					AddedLines: []AddedLine{
						{Number: 1, Text: "package main"},
						{Number: 2, Text: "// TODO: space path"},
					},
				},
				{
					Path:        "日本語 file.go",
					AddedRanges: []LineRange{{Start: 1, End: 2}},
					AddedLines: []AddedLine{
						{Number: 1, Text: "package main"},
						{Number: 2, Text: "// HACK: quoted space path"},
					},
				},
			},
		},
		{
			name: "added line starting with quoted header prefix stays in hunk",
			diff: "diff --git a/notes.txt b/notes.txt\n" +
				"--- /dev/null\n" +
				"+++ b/notes.txt\n" +
				"@@ -0,0 +1 @@\n" +
				"+++ \"b/fake.txt\" # TODO: literal line\n",
			expected: []File{{
				Path:        "notes.txt",
				AddedRanges: []LineRange{{Start: 1, End: 1}},
				AddedLines:  []AddedLine{{Number: 1, Text: "++ \"b/fake.txt\" # TODO: literal line"}},
			}},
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
			expected: []File{{
				Path:        "normal.go",
				AddedRanges: []LineRange{{Start: 2, End: 2}},
				AddedLines:  []AddedLine{{Number: 2, Text: "// TODO: normal file"}},
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Parse(tt.diff).Files; !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("Parse() = %#v, expected %#v", got, tt.expected)
			}
		})
	}
}
