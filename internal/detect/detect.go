// Package detect extracts TODO-style comments from parsed diffs and file contents.
package detect

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Suree33/gh-pr-todo/internal/diff"
	"github.com/Suree33/gh-pr-todo/pkg/types"
	"github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
)

var commentNodeTypes = map[string]bool{
	"comment":               true,
	"line_comment":          true,
	"block_comment":         true,
	"documentation_comment": true,
}

func sortedTODOTypes(todoTypes []string) []string {
	sorted := make([]string, 0, len(todoTypes))
	for _, todoType := range todoTypes {
		if strings.TrimSpace(todoType) != "" {
			sorted = append(sorted, todoType)
		}
	}
	sort.Slice(sorted, func(i, j int) bool {
		if len(sorted[i]) != len(sorted[j]) {
			return len(sorted[i]) > len(sorted[j])
		}
		return sorted[i] < sorted[j]
	})
	return sorted
}

func todoTypeAlternation(todoTypes []string) string {
	sorted := sortedTODOTypes(todoTypes)
	quoted := make([]string, len(sorted))
	for i, todoType := range sorted {
		quoted[i] = regexp.QuoteMeta(todoType)
	}
	return strings.Join(quoted, "|")
}

// compileMarkerRegex builds a case-insensitive regex that matches configured
// markers at the start of comment body text after comment syntax is removed.
func compileMarkerRegex(todoTypes []string) *regexp.Regexp {
	alternation := todoTypeAlternation(todoTypes)
	if alternation == "" {
		return regexp.MustCompile(`a^`)
	}
	pattern := fmt.Sprintf(`(?i)^\s*((%s)(?:$|[^[:alnum:]_].*))`, alternation)
	return regexp.MustCompile(pattern)
}

// PathsRequiringContents returns supported changed files whose added lines
// may contain one of the configured TODO markers. This is a pre-filter for
// content fetching; Tree-sitter comment nodes make the final decision.
func PathsRequiringContents(parsed diff.Diff, todoTypes []string) []string {
	re := compileMarkerRegex(todoTypes)
	var paths []string
	seen := make(map[string]struct{})

	for _, file := range parsed.Files {
		entry := grammars.DetectLanguage(file.Path)
		if file.Path == "" || entry == nil {
			continue
		}
		if _, exists := seen[file.Path]; exists {
			continue
		}
		syntax := commentSyntaxForLanguage(entry.Name)
		for _, line := range file.AddedLines {
			if !matchPrefilterLine(line.Text, syntax, re) {
				continue
			}
			seen[file.Path] = struct{}{}
			paths = append(paths, file.Path)
			break
		}
	}
	return paths
}

// ExtractTODOs extracts TODO comments using Tree-sitter for supported
// languages, falling back to regex for unsupported files or missing contents.
func ExtractTODOs(parsed diff.Diff, files map[string][]byte, todoTypes []string) []types.TODO {
	re := compileMarkerRegex(todoTypes)
	var todos []types.TODO
	missing := make(map[string]bool)

	for _, file := range parsed.Files {
		if len(file.AddedRanges) == 0 {
			continue
		}

		content, ok := files[file.Path]
		if !ok {
			missing[file.Path] = true
			continue
		}

		if found := parseTODOsWithTreeSitter(file, content, re); found != nil {
			todos = append(todos, found...)
		} else {
			todos = append(todos, parseTODOsWithRegex(file, content, re)...)
		}
	}

	if len(missing) > 0 {
		for _, file := range parsed.Files {
			if !missing[file.Path] {
				continue
			}
			todos = append(todos, parseAddedLinesWithRegex(file, re)...)
		}
	}

	return todos
}

// parseTODOsWithTreeSitter uses Tree-sitter to parse the file and extract TODO comments
// from comment nodes that intersect with added lines. Returns nil if the language
// is unsupported or parsing fails.
func parseTODOsWithTreeSitter(file diff.File, content []byte, re *regexp.Regexp) []types.TODO {
	entry := grammars.DetectLanguage(file.Path)
	if entry == nil {
		return nil
	}

	bt, err := grammars.ParseFilePooled(file.Path, content)
	if err != nil { // coverage-ignore: only an incompatible grammar fails a non-strict parse; the caller falls back to regex
		return nil
	}
	defer bt.Release()

	root := bt.RootNode()
	if root == nil { // coverage-ignore: a successful parse always yields a root; kept as a guard against the library
		return nil
	}

	todos := make([]types.TODO, 0)
	syntax := commentSyntaxForLanguage(entry.Name)
	walkTree(root, bt, file, &todos, re, syntax)
	return todos
}

// walkTree recursively walks the AST and collects TODO comments from comment nodes.
func walkTree(node *gotreesitter.Node, bt *gotreesitter.BoundTree, file diff.File, todos *[]types.TODO, re *regexp.Regexp, syntax commentSyntax) {
	nodeType := bt.NodeType(node)
	if isCommentNode(nodeType) {
		extractTODOsFromComment(node, bt, file, todos, re, syntax)
		return
	}

	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil {
			walkTree(child, bt, file, todos, re, syntax)
		}
	}
}

// isCommentNode returns true if the node type represents a comment.
func isCommentNode(nodeType string) bool {
	if commentNodeTypes[nodeType] {
		return true
	}
	return strings.Contains(nodeType, "comment")
}

// extractTODOsFromComment checks if a comment node intersects with added lines
// and extracts TODO markers from the comment body with its syntax removed.
func extractTODOsFromComment(node *gotreesitter.Node, bt *gotreesitter.BoundTree, file diff.File, todos *[]types.TODO, re *regexp.Regexp, syntax commentSyntax) {
	nodeStartLine := int(node.StartPoint().Row) + 1

	commentText := bt.NodeText(node)
	lines := strings.Split(commentText, "\n")
	normalizedLines := normalizeCommentLines(commentText, syntax)

	for i, line := range lines {
		fileLine := nodeStartLine + i
		if !lineInRanges(fileLine, file.AddedRanges) {
			continue
		}

		if matches := re.FindStringSubmatch(normalizedLines[i]); len(matches) > 2 {
			*todos = append(*todos, types.TODO{
				Filename: file.Path,
				Line:     fileLine,
				Comment:  strings.TrimSpace(line),
				Type:     strings.ToUpper(matches[2]),
			})
		}
	}
}

// lineInRanges returns true if line falls within any of the given ranges.
func lineInRanges(line int, ranges []diff.LineRange) bool {
	for _, lineRange := range ranges {
		if line >= lineRange.Start && line <= lineRange.End {
			return true
		}
	}
	return false
}

// parseTODOsWithRegex is the fallback that applies language-specific comment
// syntax matching against added lines identified from the file content.
func parseTODOsWithRegex(file diff.File, content []byte, re *regexp.Regexp) []types.TODO {
	var todos []types.TODO
	lines := strings.Split(string(content), "\n")
	syntax := commentSyntaxForPath(file.Path)

	for _, lineRange := range file.AddedRanges {
		for line := lineRange.Start; line <= lineRange.End && line <= len(lines); line++ {
			if comment, todoType, ok := matchFallbackLine(lines[line-1], syntax, re); ok {
				todos = append(todos, types.TODO{
					Filename: file.Path,
					Line:     line,
					Comment:  comment,
					Type:     todoType,
				})
			}
		}
	}
	return todos
}

func parseAddedLinesWithRegex(file diff.File, re *regexp.Regexp) []types.TODO {
	var todos []types.TODO
	syntax := commentSyntaxForPath(file.Path)
	for _, line := range file.AddedLines {
		if comment, todoType, ok := matchFallbackLine(line.Text, syntax, re); ok {
			todos = append(todos, types.TODO{
				Filename: file.Path,
				Line:     line.Number,
				Comment:  comment,
				Type:     todoType,
			})
		}
	}
	return todos
}

func matchPrefilterLine(line string, syntax commentSyntax, re *regexp.Regexp) bool {
	if _, _, ok := matchFallbackLine(line, syntax, re); ok {
		return true
	}
	if len(syntax.blockOpeners) == 0 && !syntax.luaLongBrackets {
		return false
	}
	normalized := normalizeContinuationCandidate(strings.TrimSpace(line), syntax)
	return len(re.FindStringSubmatch(normalized)) > 2
}

func matchFallbackLine(line string, syntax commentSyntax, re *regexp.Regexp) (string, string, bool) {
	for _, candidate := range fallbackOpenerCandidates(line, syntax) {
		normalized := normalizeCommentLines(candidate, syntax)
		if matches := re.FindStringSubmatch(normalized[0]); len(matches) > 2 {
			return candidate, strings.ToUpper(matches[2]), true
		}
	}

	candidate := strings.TrimSpace(line)
	if _, ok := longestPrefix(candidate, syntax.continuationPrefixes); !ok {
		return "", "", false
	}
	normalized := normalizeContinuationCandidate(candidate, syntax)
	if matches := re.FindStringSubmatch(normalized); len(matches) > 2 {
		return candidate, strings.ToUpper(matches[2]), true
	}
	return "", "", false
}
