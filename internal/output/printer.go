// Package output renders TODO results to the terminal.
package output

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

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

func PrintTODOs(todos []types.TODO, groupBy types.GroupBy) {
	switch groupBy {
	case types.GroupByNone:
		printFlat(todos)
	case types.GroupByFile:
		printGroupedByFile(todos)
	case types.GroupByType:
		printGroupedByType(todos)
	}
}

func isControlRune(r rune) bool {
	return r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f)
}

// sanitizeFilename escapes ASCII and C1 control characters (such as newlines
// and ANSI escape bytes) so decoded diff paths cannot inject terminal escapes
// or split line-oriented output like --name-only.
func sanitizeFilename(name string) string {
	hasControl := false
	for _, r := range name {
		if isControlRune(r) {
			hasControl = true
			break
		}
	}
	if !hasControl {
		return name
	}

	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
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

func PrintFileNames(todos []types.TODO) {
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
		fmt.Fprintln(color.Output, sanitizeFilename(file))
	}
}

func PrintCount(todos []types.TODO) {
	fmt.Fprintln(color.Output, len(todos))
}

func printFlat(todos []types.TODO) {
	for _, todo := range todos {
		fmt.Fprintf(color.Output, "* %s\n", Blue(sanitizeFilename(todo.Filename)+":"+strconv.Itoa(todo.Line)))
		fmt.Fprintf(color.Output, "  %s\n\n", todo.Comment)
	}
}

func printGroupedByFile(todos []types.TODO) {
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
		fmt.Fprintf(color.Output, "* %s\n", Blue(sanitizeFilename(filename)))
		for _, todo := range files[filename] {
			lineStr := strconv.Itoa(todo.Line)
			fmt.Fprintf(color.Output, "  %s%s: %s\n", strings.Repeat(" ", maxLineNumberLen-len(lineStr)), Green(lineStr), todo.Comment)
		}
		fmt.Fprintln(color.Output)
	}
}

func printGroupedByType(todos []types.TODO) {
	todoTypes := make(map[string][]types.TODO)
	for _, todo := range todos {
		todoTypes[todo.Type] = append(todoTypes[todo.Type], todo)
	}
	todoTypeKeys := slices.Collect(maps.Keys(todoTypes))
	slices.Sort(todoTypeKeys)
	for _, todoType := range todoTypeKeys {
		todos := todoTypes[todoType]
		fmt.Fprintf(color.Output, "%s%s%s\n", Bold("["), Bold(Magenta(todoType)), Bold("]"))
		for _, todo := range todos {
			fmt.Fprintf(color.Output, "* %s\n", Blue(sanitizeFilename(todo.Filename)+":"+strconv.Itoa(todo.Line)))
			fmt.Fprintf(color.Output, "  %s\n\n", todo.Comment)
		}
	}
}
