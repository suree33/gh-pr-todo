// Package diff parses unified diff output into per-file added lines.
package diff

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

var hunkRegex = regexp.MustCompile(`^@@\s+\-\d+(?:,\d+)?\s+\+(\d+)(?:,\d+)?\s+@@`)

// LineRange represents a 1-based inclusive line range.
type LineRange struct {
	Start int
	End   int
}

// AddedLine is one line added by the diff, with its 1-based line number in
// the destination file and its text without the leading '+'.
type AddedLine struct {
	Number int
	Text   string
}

// File holds diff metadata for a single destination file.
type File struct {
	Path        string
	AddedRanges []LineRange
	AddedLines  []AddedLine
}

// Diff is the parsed representation of unified diff output.
type Diff struct {
	Files []File
}

// Parse scans unified diff output once and returns every destination file
// with its added line ranges and added line contents.
func Parse(diffOutput string) Diff {
	var parsed Diff
	var current *File
	var lineNumber int
	var inHunk bool

	flush := func() {
		if current == nil {
			return
		}
		parsed.Files = append(parsed.Files, *current)
		current = nil
	}

	for _, line := range strings.Split(diffOutput, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
			inHunk = false
		} else if !inHunk && strings.HasPrefix(line, "+++ ") {
			flush()
			if p, ok := parseDiffDestPath(line); ok {
				current = &File{Path: p}
			}
		} else if strings.HasPrefix(line, "@@") {
			if matches := hunkRegex.FindStringSubmatch(line); len(matches) > 1 {
				if startLine, err := strconv.Atoi(matches[1]); err == nil {
					lineNumber = startLine - 1
					inHunk = true
				}
			}
		} else if inHunk && strings.HasPrefix(line, "+") {
			lineNumber++
			if current != nil {
				n := len(current.AddedRanges)
				if n > 0 && current.AddedRanges[n-1].End == lineNumber-1 {
					current.AddedRanges[n-1].End = lineNumber
				} else {
					current.AddedRanges = append(current.AddedRanges, LineRange{Start: lineNumber, End: lineNumber})
				}
				current.AddedLines = append(current.AddedLines, AddedLine{
					Number: lineNumber,
					Text:   strings.TrimPrefix(line, "+"),
				})
			}
		} else if inHunk && strings.HasPrefix(line, " ") {
			lineNumber++
		}
	}
	flush()

	return parsed
}

// parseDiffDestPath extracts and normalizes the destination path from a unified
// diff "+++ " header line, handling Git's C-style quoting and trailing tab separator.
func parseDiffDestPath(line string) (string, bool) {
	raw, ok := strings.CutPrefix(line, "+++ ")
	if !ok {
		return "", false
	}
	raw = strings.TrimSuffix(raw, "\r")
	if idx := strings.IndexByte(raw, '\t'); idx >= 0 {
		raw = raw[:idx]
	}
	if strings.HasPrefix(raw, `"`) {
		unquoted, err := strconv.Unquote(raw)
		if err != nil {
			return "", false
		}
		raw = unquoted
	}
	after, ok := strings.CutPrefix(raw, "b/")
	if !ok || after == "" {
		return "", false
	}
	return path.Clean(after), true
}
