// Package scan orchestrates fetching, parsing, detection, and reporting for one PR scan.
package scan

import (
	"fmt"

	"github.com/Suree33/gh-pr-todo/internal/detect"
	"github.com/Suree33/gh-pr-todo/internal/diff"
	"github.com/Suree33/gh-pr-todo/pkg/types"
)

// Source fetches the pull request inputs needed for a scan.
type Source interface {
	// FetchDiff returns the PR diff. The second return value is non-empty when
	// the source produced a warning while fetching the diff successfully.
	FetchDiff(repo, pr string) (diffOutput, warning string, err error)
	// FetchFilesAtPRHead fetches the current contents of paths at the PR head.
	// It may return partial contents together with an error.
	FetchFilesAtPRHead(repo, pr string, paths []string) (map[string][]byte, error)
}

// Result is the outcome of one scan.
type Result struct {
	TODOs    []types.TODO
	Warnings []string
}

// Policy selects the marker types to detect and filters findings before reporting.
type Policy interface {
	Types() []string
	FilterExcludedPaths([]types.TODO) []types.TODO
}

// Reporter consumes a successful scan result.
type Reporter interface {
	Report(Result)
}

// ReportFunc adapts a function to Reporter.
type ReportFunc func(Result)

// Report calls f(result).
func (f ReportFunc) Report(result Result) {
	f(result)
}

// Collect fetches a PR diff, fetches file contents needed for syntax-aware
// detection, extracts TODOs, filters excluded paths, and reports the result.
// Source warnings are returned to the caller instead of being written directly
// to stderr.
func Collect(source Source, repo, pr string, policy Policy, reporter Reporter) (Result, error) {
	diffOutput, diffWarning, err := source.FetchDiff(repo, pr)
	if err != nil {
		return Result{}, err
	}

	todoTypes := policy.Types()
	parsed := diff.Parse(diffOutput)
	paths := detect.PathsRequiringContents(parsed, todoTypes)
	files, fetchErr := source.FetchFilesAtPRHead(repo, pr, paths)

	var warnings []string
	if diffWarning != "" {
		warnings = append(warnings, fmt.Sprintf("Warning: %s", diffWarning))
	}
	if fetchErr != nil {
		warnings = append(warnings, fmt.Sprintf("Warning: could not fetch changed file contents; falling back to diff-only parsing where needed: %v", fetchErr))
	}
	if files == nil {
		files = make(map[string][]byte)
	}

	result := Result{
		TODOs:    policy.FilterExcludedPaths(detect.ExtractTODOs(parsed, files, todoTypes)),
		Warnings: warnings,
	}
	if reporter != nil {
		reporter.Report(result)
	}
	return result, nil
}
