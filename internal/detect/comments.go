package detect

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/odvcencio/gotreesitter/grammars"
)

type commentSyntax struct {
	linePrefixes          []string
	blockOpeners          []string
	blockClosers          []string
	continuationPrefixes  []string
	luaLongBrackets       bool
	allowBareContinuation bool
}

var (
	cLineBlockCommentSyntax = commentSyntax{
		linePrefixes:          []string{"//"},
		blockOpeners:          []string{"/*"},
		blockClosers:          []string{"*/"},
		continuationPrefixes:  []string{"*"},
		allowBareContinuation: true,
	}
	hashCommentSyntax = commentSyntax{
		linePrefixes: []string{"#"},
	}
	semicolonCommentSyntax = commentSyntax{
		linePrefixes: []string{";"},
	}
	htmlCommentSyntax = commentSyntax{
		blockOpeners:          []string{"<!--"},
		blockClosers:          []string{"-->"},
		continuationPrefixes:  []string{"*"},
		allowBareContinuation: true,
	}
	luaCommentSyntax = commentSyntax{
		linePrefixes:          []string{"--"},
		luaLongBrackets:       true,
		allowBareContinuation: true,
	}
	sqlCommentSyntax = commentSyntax{
		linePrefixes:          []string{"--"},
		blockOpeners:          []string{"/*"},
		blockClosers:          []string{"*/"},
		continuationPrefixes:  []string{"*"},
		allowBareContinuation: true,
	}
	haskellCommentSyntax = commentSyntax{
		linePrefixes:          []string{"--"},
		blockOpeners:          []string{"{-"},
		blockClosers:          []string{"-}"},
		allowBareContinuation: true,
	}
	matlabCommentSyntax = commentSyntax{
		linePrefixes:          []string{"%"},
		blockOpeners:          []string{"%{"},
		blockClosers:          []string{"%}"},
		allowBareContinuation: true,
	}
	supportedFallbackCommentSyntax = commentSyntax{
		linePrefixes:          []string{"//", "#", ";"},
		blockOpeners:          []string{"/*", "<!--"},
		blockClosers:          []string{"*/", "-->"},
		continuationPrefixes:  []string{"*"},
		allowBareContinuation: true,
	}
	unknownFileCommentSyntax = commentSyntax{
		linePrefixes:         []string{"//", "#", ";"},
		blockOpeners:         []string{"/*", "<!--"},
		blockClosers:         []string{"*/", "-->"},
		continuationPrefixes: []string{"*"},
	}
)

var luaLongCommentOpener = regexp.MustCompile(`^--\[=*\[`)
var luaLongCommentCloser = regexp.MustCompile(`\]=*\]\s*$`)

func commentSyntaxForPath(path string) commentSyntax {
	entry := grammars.DetectLanguage(path)
	if entry == nil {
		return unknownFileCommentSyntax
	}
	return commentSyntaxForLanguage(entry.Name)
}

func commentSyntaxForLanguage(language string) commentSyntax {
	switch language {
	case "lua", "luau", "teal":
		return luaCommentSyntax
	case "sql":
		return sqlCommentSyntax
	case "haskell", "elm", "purescript":
		return haskellCommentSyntax
	case "matlab":
		return matlabCommentSyntax
	case "ada", "vhdl":
		return commentSyntax{linePrefixes: []string{"--"}}
	case "erlang":
		return commentSyntax{linePrefixes: []string{"%"}}
	case "fortran":
		return commentSyntax{linePrefixes: []string{"!"}}
	case "bash", "cmake", "crystal", "dockerfile", "earthfile", "elixir", "fish", "julia", "just", "make", "nim", "nix", "perl", "powershell", "python", "r", "requirements", "ruby", "starlark", "toml", "yaml":
		return hashCommentSyntax
	case "asm", "clojure", "commonlisp", "disassembly", "elisp", "ini", "racket", "scheme":
		return semicolonCommentSyntax
	case "astro", "html", "markdown", "svelte", "vue", "xml":
		return htmlCommentSyntax
	case "c", "c_sharp", "cpp", "cuda", "d", "dart", "glsl", "go", "groovy", "hare", "haxe", "hlsl", "java", "javascript", "jsdoc", "kotlin", "objc", "php", "proto", "rust", "scala", "solidity", "squirrel", "swift", "tsx", "typescript", "v", "verilog", "wgsl", "zig":
		return cLineBlockCommentSyntax
	case "less", "scss":
		return cLineBlockCommentSyntax
	case "css":
		return commentSyntax{
			blockOpeners:          []string{"/*"},
			blockClosers:          []string{"*/"},
			continuationPrefixes:  []string{"*"},
			allowBareContinuation: true,
		}
	default:
		return supportedFallbackCommentSyntax
	}
}

func normalizeCommentLines(commentText string, syntax commentSyntax) []string {
	lines := strings.Split(commentText, "\n")
	if len(lines) == 0 {
		return lines
	}

	normalized := append([]string(nil), lines...)
	first := strings.TrimLeftFunc(normalized[0], unicode.IsSpace)

	if syntax.luaLongBrackets {
		if loc := luaLongCommentOpener.FindStringIndex(first); loc != nil {
			normalized[0] = first[loc[1]:]
			stripLuaLongCloser(normalized)
			for i := range normalized {
				normalized[i] = normalizeBlockCommentLine(normalized[i], syntax)
			}
			return normalized
		}
	}

	if opener, ok := longestPrefix(first, syntax.blockOpeners); ok {
		normalized[0] = strings.TrimPrefix(first, opener)
		stripBlockCloser(normalized, syntax)
		for i := range normalized {
			normalized[i] = normalizeBlockCommentLine(normalized[i], syntax)
		}
		return normalized
	}

	if _, ok := longestPrefix(first, syntax.linePrefixes); ok {
		for i := range normalized {
			text := strings.TrimSpace(normalized[i])
			if prefix, found := longestPrefix(text, syntax.linePrefixes); found {
				text = strings.TrimSpace(strings.TrimPrefix(text, prefix))
			}
			normalized[i] = text
		}
		return normalized
	}

	for i := range normalized {
		normalized[i] = strings.TrimSpace(normalized[i])
	}
	return normalized
}

func normalizeBlockCommentLine(line string, syntax commentSyntax) string {
	text := strings.TrimSpace(line)
	if prefix, ok := longestPrefix(text, syntax.continuationPrefixes); ok {
		text = strings.TrimSpace(strings.TrimPrefix(text, prefix))
	}
	return text
}

func stripBlockCloser(lines []string, syntax commentSyntax) {
	last := len(lines) - 1
	text := strings.TrimRightFunc(lines[last], unicode.IsSpace)
	for _, closer := range syntax.blockClosers {
		if strings.HasSuffix(text, closer) {
			lines[last] = text[:len(text)-len(closer)]
			return
		}
	}
}

func stripLuaLongCloser(lines []string) {
	last := len(lines) - 1
	text := strings.TrimRightFunc(lines[last], unicode.IsSpace)
	if loc := luaLongCommentCloser.FindStringIndex(text); loc != nil {
		lines[last] = text[:loc[0]]
	}
}

func longestPrefix(text string, prefixes []string) (string, bool) {
	best := ""
	for _, prefix := range prefixes {
		if len(prefix) > len(best) && strings.HasPrefix(text, prefix) {
			best = prefix
		}
	}
	return best, best != ""
}

func openerTokens(syntax commentSyntax) []string {
	tokens := append([]string(nil), syntax.linePrefixes...)
	tokens = append(tokens, syntax.blockOpeners...)
	sort.Slice(tokens, func(i, j int) bool {
		return len(tokens[i]) > len(tokens[j])
	})
	return tokens
}

func fallbackOpenerCandidates(line string, syntax commentSyntax) []string {
	positions := make(map[int]struct{})
	for _, opener := range openerTokens(syntax) {
		for start := 0; ; {
			idx := strings.Index(line[start:], opener)
			if idx == -1 {
				break
			}
			positions[start+idx] = struct{}{}
			start += idx + len(opener)
		}
	}
	if len(positions) == 0 {
		return nil
	}

	ordered := make([]int, 0, len(positions))
	for position := range positions {
		ordered = append(ordered, position)
	}
	sort.Ints(ordered)

	candidates := make([]string, 0, len(ordered))
	for _, position := range ordered {
		candidates = append(candidates, strings.TrimSpace(line[position:]))
	}
	return candidates
}

func normalizeContinuationCandidate(line string, syntax commentSyntax) string {
	return normalizeBlockCommentLine(line, syntax)
}
