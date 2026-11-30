// Package output renders TODO results to the terminal.
package output

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Suree33/gh-pr-todo/pkg/types"
	"github.com/fatih/color"
)

var (
	Bold    = color.New(color.Bold).SprintFunc()
	Green   = color.New(color.FgGreen).SprintFunc()
	Red     = color.New(color.FgRed).SprintFunc()
	Blue    = color.New(color.FgBlue).SprintFunc()
	Magenta = color.New(color.FgMagenta).SprintFunc()
)

// Grouping selects how PrintTODOs groups TODOs in its output.
type Grouping string

const (
	GroupingNone Grouping = ""
	GroupingFile Grouping = "file"
	GroupingType Grouping = "type"
)

const (
	legacyWorkflowCommandPrefix        = "##["
	escapedLegacyWorkflowCommandPrefix = "#%23["
	modernWorkflowCommandPrefix        = "::"
	escapedModernWorkflowCommandPrefix = ":%3A"
)

func PrintTODOs(w io.Writer, todos []types.TODO, grouping Grouping, escapeWorkflowCommands bool) {
	switch grouping {
	case GroupingNone:
		printFlat(w, todos, escapeWorkflowCommands)
	case GroupingFile:
		printGroupedByFile(w, todos, escapeWorkflowCommands)
	case GroupingType:
		printGroupedByType(w, todos, escapeWorkflowCommands)
	}
}

func isControlRune(r rune) bool {
	return r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f)
}

// sanitizeTerminalText escapes ASCII and C1 control characters (such as
// newlines and ANSI escape bytes) so PR-controlled text cannot inject terminal
// escapes or split line-oriented output.
func sanitizeTerminalText(text string, escapeWorkflowCommands bool) string {
	sanitized := sanitizeTerminalControlCharacters(text)
	if escapeWorkflowCommands {
		return escapeWorkflowCommandPrefixes(sanitized)
	}
	return sanitized
}

func sanitizeTerminalControlCharacters(text string) string {
	hasControl := false
	for _, r := range text {
		if isControlRune(r) {
			hasControl = true
			break
		}
	}
	if !hasControl {
		return text
	}

	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		switch {
		case r == '\a':
			b.WriteString(`\a`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\v':
			b.WriteString(`\v`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r >= 0x80 && r <= 0x9f:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func escapeWorkflowCommandPrefixes(text string) string {
	text = strings.ReplaceAll(text, legacyWorkflowCommandPrefix, escapedLegacyWorkflowCommandPrefix)

	trimmed := strings.TrimLeftFunc(text, unicode.IsSpace)
	if !strings.HasPrefix(trimmed, modernWorkflowCommandPrefix) {
		return text
	}
	offset := len(text) - len(trimmed)
	return text[:offset] + escapedModernWorkflowCommandPrefix + text[offset+len(modernWorkflowCommandPrefix):]
}

func PrintFileNames(w io.Writer, todos []types.TODO, escapeWorkflowCommands bool) {
	if len(todos) == 0 {
		return
	}
	files := make(map[string]struct{})
	for _, todo := range todos {
		files[todo.Filename] = struct{}{}
	}
	fileNames := slices.Collect(maps.Keys(files))
	slices.Sort(fileNames)
	for _, file := range fileNames {
		fmt.Fprintln(w, sanitizeTerminalText(file, escapeWorkflowCommands))
	}
}

func PrintCount(w io.Writer, todos []types.TODO) {
	fmt.Fprintln(w, len(todos))
}

func printFlat(w io.Writer, todos []types.TODO, escapeWorkflowCommands bool) {
	for _, todo := range todos {
		fmt.Fprintf(w, "* %s\n", Blue(sanitizeTerminalText(todo.Filename, escapeWorkflowCommands)+":"+strconv.Itoa(todo.Line)))
		fmt.Fprintf(w, "  %s\n\n", sanitizeTerminalText(todo.Comment, escapeWorkflowCommands))
	}
}

func printGroupedByFile(w io.Writer, todos []types.TODO, escapeWorkflowCommands bool) {
	files := make(map[string][]types.TODO)
	maxLineNumberLen := 0
	for _, todo := range todos {
		files[todo.Filename] = append(files[todo.Filename], todo)
		if n := len(strconv.Itoa(todo.Line)); n > maxLineNumberLen {
			maxLineNumberLen = n
		}
	}
	fileNames := slices.Collect(maps.Keys(files))
	slices.Sort(fileNames)
	for _, filename := range fileNames {
		fmt.Fprintf(w, "* %s\n", Blue(sanitizeTerminalText(filename, escapeWorkflowCommands)))
		for _, todo := range files[filename] {
			lineStr := strconv.Itoa(todo.Line)
			fmt.Fprintf(w, "  %s%s: %s\n", strings.Repeat(" ", maxLineNumberLen-len(lineStr)), Green(lineStr), sanitizeTerminalText(todo.Comment, escapeWorkflowCommands))
		}
		fmt.Fprintln(w)
	}
}

func printGroupedByType(w io.Writer, todos []types.TODO, escapeWorkflowCommands bool) {
	todoTypes := make(map[string][]types.TODO)
	for _, todo := range todos {
		todoTypes[todo.Type] = append(todoTypes[todo.Type], todo)
	}
	todoTypeKeys := slices.Collect(maps.Keys(todoTypes))
	slices.Sort(todoTypeKeys)
	for _, todoType := range todoTypeKeys {
		todos := todoTypes[todoType]
		fmt.Fprintf(w, "%s%s%s\n", Bold("["), Bold(Magenta(sanitizeTerminalText(todoType, escapeWorkflowCommands))), Bold("]"))
		for _, todo := range todos {
			fmt.Fprintf(w, "* %s\n", Blue(sanitizeTerminalText(todo.Filename, escapeWorkflowCommands)+":"+strconv.Itoa(todo.Line)))
			fmt.Fprintf(w, "  %s\n\n", sanitizeTerminalText(todo.Comment, escapeWorkflowCommands))
		}
	}
}
