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

// compileTODORegex builds a case-insensitive regex that matches TODO-style
// comments for the given marker types. Marker names are escaped for literal
// matching. The result is sorted for deterministic regex construction.
func compileTODORegex(todoTypes []string) *regexp.Regexp {
	sorted := make([]string, 0, len(todoTypes))
	for _, todoType := range todoTypes {
		if strings.TrimSpace(todoType) != "" {
			sorted = append(sorted, todoType)
		}
	}
	if len(sorted) == 0 {
		return regexp.MustCompile(`a^`)
	}
	sort.Slice(sorted, func(i, j int) bool {
		if len(sorted[i]) != len(sorted[j]) {
			return len(sorted[i]) > len(sorted[j])
		}
		return sorted[i] < sorted[j]
	})

	quoted := make([]string, len(sorted))
	for i, todoType := range sorted {
		quoted[i] = regexp.QuoteMeta(todoType)
	}

	pattern := fmt.Sprintf(`(?i)((?://|#|<!--|;|/\*)\s*(%s)(?:$|[^[:alnum:]_].*))`, strings.Join(quoted, "|"))
	return regexp.MustCompile(pattern)
}

// PathsRequiringContents returns supported changed files whose added lines
// contain one of the configured TODO markers.
func PathsRequiringContents(parsed diff.Diff, todoTypes []string) []string {
	re := compileTODORegex(todoTypes)
	var paths []string
	seen := make(map[string]struct{})

	for _, file := range parsed.Files {
		if file.Path == "" || grammars.DetectLanguage(file.Path) == nil {
			continue
		}
		if _, exists := seen[file.Path]; exists {
			continue
		}
		for _, line := range file.AddedLines {
			if len(re.FindStringSubmatch(line.Text)) <= 2 {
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
	re := compileTODORegex(todoTypes)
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
	if err != nil {
		return nil
	}
	defer bt.Release()

	root := bt.RootNode()
	if root == nil {
		return nil
	}

	todos := make([]types.TODO, 0)
	walkTree(root, bt, file, &todos, re)
	return todos
}

// walkTree recursively walks the AST and collects TODO comments from comment nodes.
func walkTree(node *gotreesitter.Node, bt *gotreesitter.BoundTree, file diff.File, todos *[]types.TODO, re *regexp.Regexp) {
	nodeType := bt.NodeType(node)
	if isCommentNode(nodeType) {
		extractTODOsFromComment(node, bt, file, todos, re)
		return
	}

	for i := 0; i < node.ChildCount(); i++ {
		child := node.Child(i)
		if child != nil {
			walkTree(child, bt, file, todos, re)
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
// and extracts TODO markers from it.
func extractTODOsFromComment(node *gotreesitter.Node, bt *gotreesitter.BoundTree, file diff.File, todos *[]types.TODO, re *regexp.Regexp) {
	nodeStartLine := int(node.StartPoint().Row) + 1

	commentText := bt.NodeText(node)
	lines := strings.Split(commentText, "\n")

	for i, line := range lines {
		fileLine := nodeStartLine + i
		if !lineInRanges(fileLine, file.AddedRanges) {
			continue
		}

		if matches := re.FindStringSubmatch(line); len(matches) > 2 {
			*todos = append(*todos, types.TODO{
				Filename: file.Path,
				Line:     fileLine,
				Comment:  strings.TrimSpace(matches[1]),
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

// parseTODOsWithRegex is the fallback that applies regex matching against
// added lines identified from the file content.
func parseTODOsWithRegex(file diff.File, content []byte, re *regexp.Regexp) []types.TODO {
	var todos []types.TODO
	lines := strings.Split(string(content), "\n")

	for _, lineRange := range file.AddedRanges {
		for line := lineRange.Start; line <= lineRange.End && line <= len(lines); line++ {
			text := lines[line-1]
			if matches := re.FindStringSubmatch(text); len(matches) > 2 {
				todos = append(todos, types.TODO{
					Filename: file.Path,
					Line:     line,
					Comment:  strings.TrimSpace(matches[1]),
					Type:     strings.ToUpper(matches[2]),
				})
			}
		}
	}
	return todos
}

func parseAddedLinesWithRegex(file diff.File, re *regexp.Regexp) []types.TODO {
	var todos []types.TODO
	for _, line := range file.AddedLines {
		if matches := re.FindStringSubmatch(line.Text); len(matches) > 2 {
			todos = append(todos, types.TODO{
				Filename: file.Path,
				Line:     line.Number,
				Comment:  strings.TrimSpace(matches[1]),
				Type:     strings.ToUpper(matches[2]),
			})
		}
	}
	return todos
}
