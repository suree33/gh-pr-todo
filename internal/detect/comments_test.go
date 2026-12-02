package detect

import (
	"reflect"
	"testing"
)

func TestCommentSyntaxForLanguage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		language string
		want     commentSyntax
	}{
		{language: "lua", want: luaCommentSyntax},
		{language: "sql", want: sqlCommentSyntax},
		{language: "haskell", want: haskellCommentSyntax},
		{language: "matlab", want: matlabCommentSyntax},
		{language: "ada", want: commentSyntax{linePrefixes: []string{"--"}}},
		{language: "erlang", want: commentSyntax{linePrefixes: []string{"%"}}},
		{language: "fortran", want: commentSyntax{linePrefixes: []string{"!"}}},
		{language: "python", want: hashCommentSyntax},
		{language: "clojure", want: semicolonCommentSyntax},
		{language: "asm", want: genericCommentSyntax},
		{language: "php", want: genericCommentSyntax},
		{language: "vue", want: genericCommentSyntax},
		{language: "html", want: htmlCommentSyntax},
		{language: "go", want: cLineBlockCommentSyntax},
		{language: "scss", want: cLineBlockCommentSyntax},
		{language: "less", want: cLineBlockCommentSyntax},
		{language: "css", want: commentSyntax{
			blockOpeners:         []string{"/*"},
			blockClosers:         []string{"*/"},
			continuationPrefixes: []string{"*"},
		}},
		{language: "unknown-language", want: genericCommentSyntax},
	}

	for _, tt := range tests {
		t.Run(tt.language, func(t *testing.T) {
			if got := commentSyntaxForLanguage(tt.language); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("commentSyntaxForLanguage() = %#v, expected %#v", got, tt.want)
			}
		})
	}
}

func TestCommentSyntaxForPath(t *testing.T) {
	t.Parallel()
	if got := commentSyntaxForPath("main.go"); !reflect.DeepEqual(got, cLineBlockCommentSyntax) {
		t.Errorf("commentSyntaxForPath(main.go) = %#v, expected %#v", got, cLineBlockCommentSyntax)
	}
	if got := commentSyntaxForPath("config.unknown"); !reflect.DeepEqual(got, genericCommentSyntax) {
		t.Errorf("commentSyntaxForPath(config.unknown) = %#v, expected %#v", got, genericCommentSyntax)
	}
}

func TestNormalizeCommentLines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		text   string
		syntax commentSyntax
		want   []string
	}{
		{
			name:   "C-style block with decorated continuation",
			text:   "/*\n * TODO: task\n */",
			syntax: cLineBlockCommentSyntax,
			want:   []string{"", "TODO: task", ""},
		},
		{
			name:   "single-line C-style block",
			text:   "/* TODO: task */",
			syntax: cLineBlockCommentSyntax,
			want:   []string{"TODO: task"},
		},
		{
			name:   "Lua long bracket with level",
			text:   "--[=[\nTODO: task\n]=]",
			syntax: luaCommentSyntax,
			want:   []string{"", "TODO: task", ""},
		},
		{
			name:   "HTML block",
			text:   "<!--\nTODO: task\n-->",
			syntax: htmlCommentSyntax,
			want:   []string{"", "TODO: task", ""},
		},
		{
			name:   "grouped line comments",
			text:   "-- TODO: first\n-- FIXME: second",
			syntax: haskellCommentSyntax,
			want:   []string{"TODO: first", "FIXME: second"},
		},
		{
			name:   "plain comment body",
			text:   "TODO: task",
			syntax: cLineBlockCommentSyntax,
			want:   []string{"TODO: task"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeCommentLines(tt.text, tt.syntax); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("normalizeCommentLines() = %#v, expected %#v", got, tt.want)
			}
		})
	}
}

func TestFallbackOpenerCandidatesFindsLaterOpeners(t *testing.T) {
	t.Parallel()
	line := "++ b/foo; // TODO: candidate"
	want := []string{"; // TODO: candidate", "// TODO: candidate"}
	if got := fallbackOpenerCandidates(line, genericCommentSyntax); !reflect.DeepEqual(got, want) {
		t.Fatalf("fallbackOpenerCandidates() = %#v, expected %#v", got, want)
	}

	comment, todoType, ok := matchFallbackLine(line, genericCommentSyntax, compileMarkerRegex([]string{"TODO"}))
	if !ok {
		t.Fatal("matchFallbackLine() did not match")
	}
	if comment != "// TODO: candidate" || todoType != "TODO" {
		t.Fatalf("matchFallbackLine() = (%q, %q), expected (%q, %q)", comment, todoType, "// TODO: candidate", "TODO")
	}
}
