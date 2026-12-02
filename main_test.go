package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Suree33/gh-pr-todo/internal/pathfilter"
	"github.com/Suree33/gh-pr-todo/internal/todotype"
	"github.com/spf13/pflag"
)

type stubFetcher struct {
	diff       string
	diffErr    error
	files      map[string][]byte
	filesErr   error
	gotRepo    string
	gotPR      string
	gotPaths   []string
	diffCalls  int
	filesCalls int
}

func (s *stubFetcher) FetchDiff(repo, pr string) (string, string, error) {
	s.diffCalls++
	s.gotRepo, s.gotPR = repo, pr
	return s.diff, "", s.diffErr
}

func (s *stubFetcher) FetchFilesAtPRHead(repo, pr string, paths []string) (map[string][]byte, error) {
	s.filesCalls++
	s.gotPaths = append([]string(nil), paths...)
	return s.files, s.filesErr
}

// captureAll runs fn with injected output/error buffers while capturing any
// accidental writes to os.Stdout. The first return value is the injected output.
func captureAll(t *testing.T, fn func(out, errOut io.Writer)) (out, stdout, stderr string) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	stdout = captureStdout(t, func() {
		fn(&outBuf, &errBuf)
	})
	return outBuf.String(), stdout, errBuf.String()
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	return capturePipe(t, &os.Stdout, fn)
}

func capturePipe(t *testing.T, target **os.File, fn func()) string {
	t.Helper()
	original := *target
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	*target = w
	defer func() { *target = original }()

	fn()

	if err := w.Close(); err != nil {
		t.Fatalf("w.Close() error = %v", err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("io.ReadAll() error = %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("r.Close() error = %v", err)
	}
	return string(out)
}

const sampleDiff = `diff --git a/foo.go b/foo.go
index 0000000..1111111 100644
--- a/foo.go
+++ b/foo.go
@@ -1,1 +1,2 @@
 package foo
+// TODO: add bar
`

// noteOnlyDiff is a diff with a NOTE comment (no warning-level tokens).
const noteOnlyDiff = `diff --git a/note.go b/note.go
index 0000000..1111111 100644
--- a/note.go
+++ b/note.go
@@ -1,1 +1,2 @@
 package note
+// NOTE: test note
`

func TestRunMain(t *testing.T) {
	tests := []struct {
		name        string
		fetcher     *stubFetcher
		groupBy     groupBy
		wantErr     string
		wantContain []string
		wantStderr  string
	}{
		{
			name:    "fetch error returned",
			fetcher: &stubFetcher{diffErr: errors.New("diff failed")},
			wantErr: "diff failed",
			wantContain: []string{
				"Fetching PR diff...",
			},
		},
		{
			name: "no TODOs prints message",
			fetcher: &stubFetcher{
				diff:  "",
				files: map[string][]byte{},
			},
			wantContain: []string{
				"Fetching PR diff...",
				"No TODO-style comments found in the diff.",
			},
		},
		{
			name: "TODOs printed flat",
			fetcher: &stubFetcher{
				diff:  sampleDiff,
				files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
			},
			groupBy: groupByNone,
			wantContain: []string{
				"Found 1 TODO-style comment(s)",
				"foo.go:2",
				"// TODO: add bar",
			},
		},
		{
			name: "TODOs grouped by file",
			fetcher: &stubFetcher{
				diff:  sampleDiff,
				files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
			},
			groupBy: groupByFile,
			wantContain: []string{
				"Found 1 TODO-style comment(s)",
				"foo.go",
				"2: // TODO: add bar",
			},
		},
		{
			name: "TODOs grouped by type",
			fetcher: &stubFetcher{
				diff:  sampleDiff,
				files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
			},
			groupBy: groupByType,
			wantContain: []string{
				"Found 1 TODO-style comment(s)",
				"[TODO]",
				"foo.go:2",
			},
		},
		{
			name: "FetchFilesAtPRHead error logs warning and continues",
			fetcher: &stubFetcher{
				diff:     sampleDiff,
				files:    nil,
				filesErr: errors.New("contents failed"),
			},
			wantContain: []string{
				"Found 1 TODO-style comment(s)",
			},
			wantStderr: "Warning: could not fetch changed file contents",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotErr error
			out, stdout, gotStderr := captureAll(t, func(out, errOut io.Writer) {
				_, gotErr = runMain(tt.fetcher, "o/r", "1", tt.groupBy, false, todotype.DefaultPolicy(), out, errOut)
			})

			if tt.wantErr != "" {
				if gotErr == nil || gotErr.Error() != tt.wantErr {
					t.Fatalf("runMain() error = %v, expected %q", gotErr, tt.wantErr)
				}
			} else if gotErr != nil {
				t.Fatalf("runMain() unexpected error = %v", gotErr)
			}
			for _, want := range tt.wantContain {
				if !strings.Contains(out, want) {
					t.Fatalf("runMain() output = %q, expected to contain %q", out, want)
				}
			}
			if tt.wantStderr == "" && gotStderr != "" {
				t.Fatalf("runMain() unexpected stderr = %q", gotStderr)
			}
			if tt.wantStderr != "" && !strings.Contains(gotStderr, tt.wantStderr) {
				t.Fatalf("runMain() stderr = %q, expected to contain %q", gotStderr, tt.wantStderr)
			}
			if stdout != "" {
				t.Fatalf("runMain() unexpected os.Stdout write = %q", stdout)
			}
			if tt.fetcher.gotRepo != "o/r" || tt.fetcher.gotPR != "1" {
				t.Fatalf("fetcher received repo=%q pr=%q, expected o/r and 1", tt.fetcher.gotRepo, tt.fetcher.gotPR)
			}
		})
	}
}

func assertSilentChannels(t *testing.T, label, stdout, stderr string) {
	t.Helper()
	if stdout != "" {
		t.Fatalf("%s unexpected os.Stdout write = %q", label, stdout)
	}
	if stderr != "" {
		t.Fatalf("%s unexpected os.Stderr write = %q", label, stderr)
	}
}

func TestRunCount(t *testing.T) {
	t.Run("fetch error returned", func(t *testing.T) {
		fetcher := &stubFetcher{diffErr: errors.New("boom")}
		var err error
		out, stdout, stderr := captureAll(t, func(out, errOut io.Writer) {
			_, err = runCount(fetcher, "", "", todotype.DefaultPolicy(), out, errOut)
		})
		if err == nil || err.Error() != "boom" {
			t.Fatalf("runCount() error = %v, expected boom", err)
		}
		assertSilentChannels(t, "runCount()", stdout, stderr)
		if out != "" {
			t.Fatalf("runCount() unexpected output = %q", out)
		}
	})

	t.Run("prints count on success", func(t *testing.T) {
		fetcher := &stubFetcher{
			diff:  sampleDiff,
			files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
		}
		var err error
		out, stdout, stderr := captureAll(t, func(out, errOut io.Writer) {
			_, err = runCount(fetcher, "o/r", "1", todotype.DefaultPolicy(), out, errOut)
		})
		if err != nil {
			t.Fatalf("runCount() unexpected error = %v", err)
		}
		assertSilentChannels(t, "runCount()", stdout, stderr)
		if strings.TrimSpace(out) != "1" {
			t.Fatalf("runCount() output = %q, expected %q", out, "1")
		}
		if fetcher.gotRepo != "o/r" || fetcher.gotPR != "1" {
			t.Fatalf("fetcher received repo=%q pr=%q, expected o/r and 1", fetcher.gotRepo, fetcher.gotPR)
		}
	})
}

func TestRunNameOnly(t *testing.T) {
	t.Run("fetch error returned", func(t *testing.T) {
		fetcher := &stubFetcher{diffErr: errors.New("boom")}
		var err error
		out, stdout, stderr := captureAll(t, func(out, errOut io.Writer) {
			_, err = runNameOnly(fetcher, "", "", false, todotype.DefaultPolicy(), out, errOut)
		})
		if err == nil || err.Error() != "boom" {
			t.Fatalf("runNameOnly() error = %v, expected boom", err)
		}
		assertSilentChannels(t, "runNameOnly()", stdout, stderr)
		if out != "" {
			t.Fatalf("runNameOnly() unexpected output = %q", out)
		}
	})

	t.Run("prints file names on success", func(t *testing.T) {
		fetcher := &stubFetcher{
			diff:  sampleDiff,
			files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
		}
		var err error
		out, stdout, stderr := captureAll(t, func(out, errOut io.Writer) {
			_, err = runNameOnly(fetcher, "o/r", "1", false, todotype.DefaultPolicy(), out, errOut)
		})
		if err != nil {
			t.Fatalf("runNameOnly() unexpected error = %v", err)
		}
		assertSilentChannels(t, "runNameOnly()", stdout, stderr)
		if strings.TrimSpace(out) != "foo.go" {
			t.Fatalf("runNameOnly() output = %q, expected %q", out, "foo.go")
		}
		if fetcher.gotRepo != "o/r" || fetcher.gotPR != "1" {
			t.Fatalf("fetcher received repo=%q pr=%q, expected o/r and 1", fetcher.gotRepo, fetcher.gotPR)
		}
	})

	t.Run("no TODOs prints nothing", func(t *testing.T) {
		fetcher := &stubFetcher{diff: "", files: map[string][]byte{}}
		var err error
		out, stdout, stderr := captureAll(t, func(out, errOut io.Writer) {
			_, err = runNameOnly(fetcher, "", "", false, todotype.DefaultPolicy(), out, errOut)
		})
		if err != nil {
			t.Fatalf("runNameOnly() unexpected error = %v", err)
		}
		assertSilentChannels(t, "runNameOnly()", stdout, stderr)
		if out != "" {
			t.Fatalf("runNameOnly() output = %q, expected empty", out)
		}
	})
}

func TestRunJSON(t *testing.T) {
	t.Run("fetch error returned without output", func(t *testing.T) {
		fetcher := &stubFetcher{diffErr: errors.New("boom")}
		var err error
		out, stdout, stderr := captureAll(t, func(out, errOut io.Writer) {
			_, err = runJSON(fetcher, "", "", todotype.DefaultPolicy(), out, errOut)
		})
		if err == nil || err.Error() != "boom" {
			t.Fatalf("runJSON() error = %v, expected boom", err)
		}
		assertSilentChannels(t, "runJSON()", stdout, stderr)
		if out != "" {
			t.Fatalf("runJSON() unexpected output = %q", out)
		}
	})

	t.Run("prints fixed JSON schema", func(t *testing.T) {
		fetcher := &stubFetcher{
			diff:  sampleDiff,
			files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
		}
		var result runResult
		var err error
		out, stdout, stderr := captureAll(t, func(out, errOut io.Writer) {
			result, err = runJSON(fetcher, "o/r", "1", todotype.DefaultPolicy(), out, errOut)
		})
		if err != nil {
			t.Fatalf("runJSON() unexpected error = %v", err)
		}
		assertSilentChannels(t, "runJSON()", stdout, stderr)
		want := `{
  "count": 1,
  "todos": [
    {
      "type": "TODO",
      "severity": "notice",
      "path": "foo.go",
      "line": 2,
      "comment": "// TODO: add bar"
    }
  ]
}
`
		if out != want {
			t.Fatalf("runJSON() output mismatch\n--- want ---\n%s\n--- got ---\n%s", want, out)
		}
		if result.totalCount != 1 || result.ciFailingCount != 0 {
			t.Fatalf("runJSON() result = %+v, expected totalCount=1 ciFailingCount=0", result)
		}
	})

	t.Run("empty result uses empty array", func(t *testing.T) {
		fetcher := &stubFetcher{diff: "", files: map[string][]byte{}}
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, err = runJSON(fetcher, "", "", todotype.DefaultPolicy(), out, errOut)
		})
		if err != nil {
			t.Fatalf("runJSON() unexpected error = %v", err)
		}
		want := "{\n  \"count\": 0,\n  \"todos\": []\n}\n"
		if out != want {
			t.Fatalf("runJSON() empty output = %q, want %q", out, want)
		}
	})

	t.Run("GitHub Actions does not emit annotations or human output", func(t *testing.T) {
		t.Setenv("GITHUB_ACTIONS", "true")
		fetcher := &stubFetcher{
			diff:  sampleDiff,
			files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
		}
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, err = runJSON(fetcher, "o/r", "1", todotype.DefaultPolicy(), out, errOut)
		})
		if err != nil {
			t.Fatalf("runJSON() unexpected error = %v", err)
		}
		if strings.Contains(out, "::notice") || strings.Contains(out, "::warning") || strings.Contains(out, "::error") {
			t.Fatalf("runJSON() emitted workflow command: %q", out)
		}
		if strings.Contains(out, "Fetching PR diff") || strings.Contains(out, "Found 1 TODO-style comment") {
			t.Fatalf("runJSON() emitted human-readable output: %q", out)
		}
	})
}

func TestRunScanAndOutputWritesJSONFileFromOneScan(t *testing.T) {
	wantJSON := `{
  "count": 1,
  "todos": [
    {
      "type": "TODO",
      "severity": "notice",
      "path": "foo.go",
      "line": 2,
      "comment": "// TODO: add bar"
    }
  ]
}
`
	tests := []struct {
		name         string
		options      func(path string) cliOptions
		gha          bool
		wantOut      string
		wantOutParts []string
	}{
		{
			name: "default human output keeps stdout and writes JSON file",
			options: func(path string) cliOptions {
				return cliOptions{jsonFile: path}
			},
			wantOutParts: []string{"Found 1 TODO-style comment(s)", "foo.go:2", "// TODO: add bar"},
		},
		{
			name: "GitHub Actions output keeps annotations and writes JSON file",
			options: func(path string) cliOptions {
				return cliOptions{jsonFile: path}
			},
			gha:          true,
			wantOutParts: []string{"Found 1 TODO-style comment(s)", "::notice file=foo.go,line=2,title=TODO::// TODO: add bar"},
		},
		{
			name: "count output keeps stdout and writes JSON file",
			options: func(path string) cliOptions {
				return cliOptions{isCount: true, jsonFile: path}
			},
			wantOut: "1\n",
		},
		{
			name: "name-only output keeps stdout and writes JSON file",
			options: func(path string) cliOptions {
				return cliOptions{nameOnly: true, jsonFile: path}
			},
			wantOut: "foo.go\n",
		},
		{
			name: "json output writes matching stdout and file",
			options: func(path string) cliOptions {
				return cliOptions{isJSON: true, jsonFile: path}
			},
			wantOut: wantJSON,
		},
		{
			name: "json-file does not change output precedence",
			options: func(path string) cliOptions {
				return cliOptions{nameOnly: true, isCount: true, isJSON: true, jsonFile: path}
			},
			wantOut: "foo.go\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonPath := filepath.Join(t.TempDir(), "scan.json")
			fetcher := &stubFetcher{
				diff:  sampleDiff,
				files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
			}
			var result runResult
			var err error
			out, stdout, stderr := captureAll(t, func(out, errOut io.Writer) {
				result, err = runScanAndOutput(fetcher, tt.options(jsonPath), tt.gha, todotype.DefaultPolicy(), out, errOut)
			})
			if err != nil {
				t.Fatalf("runScanAndOutput() unexpected error = %v", err)
			}
			assertSilentChannels(t, "runScanAndOutput()", stdout, stderr)
			if fetcher.diffCalls != 1 || fetcher.filesCalls != 1 {
				t.Fatalf("scan calls = (%d diff, %d files), want (1, 1)", fetcher.diffCalls, fetcher.filesCalls)
			}
			if tt.wantOut != "" && out != tt.wantOut {
				t.Fatalf("stdout output = %q, want %q", out, tt.wantOut)
			}
			for _, want := range tt.wantOutParts {
				if !strings.Contains(out, want) {
					t.Fatalf("stdout output = %q, expected to contain %q", out, want)
				}
			}
			data, err := os.ReadFile(jsonPath)
			if err != nil {
				t.Fatalf("os.ReadFile() error = %v", err)
			}
			if string(data) != wantJSON {
				t.Fatalf("JSON file mismatch\n--- want ---\n%s\n--- got ---\n%s", wantJSON, data)
			}
			if len(result.todos) != 1 || result.totalCount != 1 {
				t.Fatalf("run result has %d findings and count %d, want 1 and 1", len(result.todos), result.totalCount)
			}
		})
	}
}

func TestRunScanAndOutputReturnsJSONFileError(t *testing.T) {
	jsonPath := filepath.Join(t.TempDir(), "missing", "scan.json")
	fetcher := &stubFetcher{
		diff:  sampleDiff,
		files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
	}
	var err error
	out, stdout, stderr := captureAll(t, func(out, errOut io.Writer) {
		_, err = runScanAndOutput(fetcher, cliOptions{isCount: true, jsonFile: jsonPath}, false, todotype.DefaultPolicy(), out, errOut)
	})
	if err == nil || !strings.Contains(err.Error(), "creating JSON output file") {
		t.Fatalf("runScanAndOutput() error = %v, expected creating JSON output file", err)
	}
	assertSilentChannels(t, "runScanAndOutput()", stdout, stderr)
	if out != "1\n" {
		t.Fatalf("stdout output = %q, want count output before file error", out)
	}
	if fetcher.diffCalls != 1 || fetcher.filesCalls != 1 {
		t.Fatalf("scan calls = (%d diff, %d files), want (1, 1)", fetcher.diffCalls, fetcher.filesCalls)
	}
}

func TestSelectOutputMode(t *testing.T) {
	tests := []struct {
		name string
		opts cliOptions
		want outputMode
	}{
		{name: "default", opts: cliOptions{}, want: outputModeDefault},
		{name: "json", opts: cliOptions{isJSON: true}, want: outputModeJSON},
		{name: "count beats json", opts: cliOptions{isJSON: true, isCount: true}, want: outputModeCount},
		{name: "name-only beats count and json", opts: cliOptions{isJSON: true, isCount: true, nameOnly: true}, want: outputModeNameOnly},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := selectOutputMode(tt.opts); got != tt.want {
				t.Fatalf("selectOutputMode() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsCI(t *testing.T) {
	tests := []struct {
		name  string
		value string
		set   bool
		want  bool
	}{
		{name: "unset returns false", set: false, want: false},
		{name: "empty returns false", value: "", set: true, want: false},
		{name: "CI=1 returns true", value: "1", set: true, want: true},
		{name: "CI=true returns true", value: "true", set: true, want: true},
		{name: "CI=True (mixed case) returns true", value: "True", set: true, want: true},
		{name: "CI=TRUE (uppercase) returns true", value: "TRUE", set: true, want: true},
		{name: "CI=t returns true", value: "t", set: true, want: true},
		{name: "CI=T returns true", value: "T", set: true, want: true},
		{name: " CI= surrounded by whitespace returns true", value: "  true  ", set: true, want: true},
		{name: "CI=false returns false", value: "false", set: true, want: false},
		{name: "CI=0 returns false", value: "0", set: true, want: false},
		{name: "CI=yes returns false", value: "yes", set: true, want: false},
		{name: "CI=on returns false", value: "on", set: true, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GITHUB_ACTIONS", "")
			if tt.set {
				t.Setenv("CI", tt.value)
			} else {
				if err := os.Unsetenv("CI"); err != nil {
					t.Fatalf("os.Unsetenv() error = %v", err)
				}
				t.Cleanup(func() { _ = os.Unsetenv("CI") })
			}
			if got := isCI(); got != tt.want {
				t.Fatalf("isCI() = %v, expected %v (CI set=%v value=%q)", got, tt.want, tt.set, tt.value)
			}
		})
	}
}

func TestIsCIPromotedByGitHubActions(t *testing.T) {
	tests := []struct {
		name        string
		ci          string
		ciSet       bool
		githubValue string
		want        bool
	}{
		{name: "GITHUB_ACTIONS=true forces CI true even when CI unset", ciSet: false, githubValue: "true", want: true},
		{name: "GITHUB_ACTIONS=true forces CI true even when CI=false", ci: "false", ciSet: true, githubValue: "true", want: true},
		{name: "GITHUB_ACTIONS=1 forces CI true even when CI=0", ci: "0", ciSet: true, githubValue: "1", want: true},
		{name: "GITHUB_ACTIONS=false does not force CI true", ci: "false", ciSet: true, githubValue: "false", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.ciSet {
				t.Setenv("CI", tt.ci)
			} else {
				if err := os.Unsetenv("CI"); err != nil {
					t.Fatalf("os.Unsetenv() error = %v", err)
				}
				t.Cleanup(func() { _ = os.Unsetenv("CI") })
			}
			t.Setenv("GITHUB_ACTIONS", tt.githubValue)
			if got := isCI(); got != tt.want {
				t.Fatalf("isCI() = %v, expected %v (CI set=%v value=%q, GITHUB_ACTIONS=%q)", got, tt.want, tt.ciSet, tt.ci, tt.githubValue)
			}
		})
	}
}

func TestIsGitHubActions(t *testing.T) {
	tests := []struct {
		name  string
		value string
		set   bool
		want  bool
	}{
		{name: "unset returns false", set: false, want: false},
		{name: "empty returns false", value: "", set: true, want: false},
		{name: "GITHUB_ACTIONS=true returns true", value: "true", set: true, want: true},
		{name: "GITHUB_ACTIONS=1 returns true", value: "1", set: true, want: true},
		{name: "GITHUB_ACTIONS=false returns false", value: "false", set: true, want: false},
		{name: "GITHUB_ACTIONS=0 returns false", value: "0", set: true, want: false},
		{name: "GITHUB_ACTIONS surrounded by whitespace returns true", value: "  true  ", set: true, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.set {
				t.Setenv("GITHUB_ACTIONS", tt.value)
			} else {
				if err := os.Unsetenv("GITHUB_ACTIONS"); err != nil {
					t.Fatalf("os.Unsetenv() error = %v", err)
				}
				t.Cleanup(func() { _ = os.Unsetenv("GITHUB_ACTIONS") })
			}
			if got := isGitHubActions(); got != tt.want {
				t.Fatalf("isGitHubActions() = %v, expected %v (GITHUB_ACTIONS set=%v value=%q)", got, tt.want, tt.set, tt.value)
			}
		})
	}
}

func TestRunFunctionsEmitWorkflowCommands(t *testing.T) {
	fetcher := &stubFetcher{
		diff:  sampleDiff,
		files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
	}
	wantLine := "::notice file=foo.go,line=2,title=TODO::// TODO: add bar"

	t.Run("runMain emits when gha=true", func(t *testing.T) {
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, _ = runMain(fetcher, "o/r", "1", groupByNone, true, todotype.DefaultPolicy(), out, errOut)
		})
		if !strings.Contains(out, wantLine) {
			t.Fatalf("runMain(gha=true) output = %q, expected to contain %q", out, wantLine)
		}
	})

	t.Run("runMain does not emit when gha=false", func(t *testing.T) {
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, _ = runMain(fetcher, "o/r", "1", groupByNone, false, todotype.DefaultPolicy(), out, errOut)
		})
		if strings.Contains(out, "::notice ") || strings.Contains(out, "::warning ") || strings.Contains(out, "::error ") {
			t.Fatalf("runMain(gha=false) unexpectedly emitted workflow command: %q", out)
		}
	})

	t.Run("runCount stdout stays plain", func(t *testing.T) {
		t.Setenv("GITHUB_ACTIONS", "true")
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, _ = runCount(fetcher, "o/r", "1", todotype.DefaultPolicy(), out, errOut)
		})
		if strings.Contains(out, "::notice") || strings.Contains(out, "::warning") || strings.Contains(out, "::error") {
			t.Fatalf("runCount must not emit workflow commands; got %q", out)
		}
	})

	t.Run("runNameOnly stdout stays plain", func(t *testing.T) {
		t.Setenv("GITHUB_ACTIONS", "true")
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, _ = runNameOnly(fetcher, "o/r", "1", true, todotype.DefaultPolicy(), out, errOut)
		})
		if strings.Contains(out, "::notice") || strings.Contains(out, "::warning") || strings.Contains(out, "::error") {
			t.Fatalf("runNameOnly must not emit workflow commands; got %q", out)
		}
	})

	t.Run("runJSON stdout stays machine-readable", func(t *testing.T) {
		t.Setenv("GITHUB_ACTIONS", "true")
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, _ = runJSON(fetcher, "o/r", "1", todotype.DefaultPolicy(), out, errOut)
		})
		if strings.Contains(out, "::notice") || strings.Contains(out, "::warning") || strings.Contains(out, "::error") {
			t.Fatalf("runJSON must not emit workflow commands; got %q", out)
		}
		if !strings.Contains(out, `"count": 1`) {
			t.Fatalf("runJSON output = %q, expected JSON count", out)
		}
	})
}

func TestExitCode(t *testing.T) {
	tests := []struct {
		name           string
		err            error
		ciFailingCount int
		ci             bool
		noCIFail       bool
		want           int
	}{
		{name: "error returns 1", err: errors.New("boom"), want: 1},
		{name: "error in CI still 1", err: errors.New("boom"), ci: true, ciFailingCount: 5, want: 1},
		{name: "no error no TODOs returns 0", want: 0},
		{name: "no error ci-failing TODOs not in CI returns 0", ciFailingCount: 3, want: 0},
		{name: "no error ci-failing TODOs in CI returns 1", ciFailingCount: 3, ci: true, want: 1},
		{name: "no error notice-only TODOs in CI returns 0", ciFailingCount: 0, ci: true, want: 0},
		{name: "no error ci-failing TODOs in CI with no-ci-fail returns 0", ciFailingCount: 3, ci: true, noCIFail: true, want: 0},
		{name: "no error zero TODOs in CI returns 0", ciFailingCount: 0, ci: true, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := exitCode(tt.err, tt.ciFailingCount, tt.ci, tt.noCIFail); got != tt.want {
				t.Fatalf("exitCode(err=%v, ciFailingCount=%d, ci=%v, noCIFail=%v) = %d, expected %d",
					tt.err, tt.ciFailingCount, tt.ci, tt.noCIFail, got, tt.want)
			}
		})
	}
}

func TestRunFunctionsReturnCIFailingCount(t *testing.T) {
	twoTODOsDiff := `diff --git a/foo.go b/foo.go
index 0000000..1111111 100644
--- a/foo.go
+++ b/foo.go
@@ -1,1 +1,3 @@
 package foo
+// TODO: add bar
+// FIXME: fix baz
`
	twoTODOsFiles := map[string][]byte{
		"foo.go": []byte("package foo\n// TODO: add bar\n// FIXME: fix baz\n"),
	}

	tests := []struct {
		name          string
		fetcher       *stubFetcher
		wantTotal     int
		wantCIFailing int
	}{
		{
			name:          "no TODOs returns 0",
			fetcher:       &stubFetcher{diff: "", files: map[string][]byte{}},
			wantTotal:     0,
			wantCIFailing: 0,
		},
		{
			name: "one notice TODO returns 0",
			fetcher: &stubFetcher{
				diff:  sampleDiff,
				files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
			},
			wantTotal:     1,
			wantCIFailing: 0,
		},
		{
			name: "notice only (NOTE) returns 0",
			fetcher: &stubFetcher{
				diff:  noteOnlyDiff,
				files: map[string][]byte{"note.go": []byte("package note\n// NOTE: test note\n")},
			},
			wantTotal:     1,
			wantCIFailing: 0,
		},
		{
			name:          "notice and warning TODOs returns 0 CI failures (warning is not error)",
			fetcher:       &stubFetcher{diff: twoTODOsDiff, files: twoTODOsFiles},
			wantTotal:     2,
			wantCIFailing: 0,
		},
	}

	for _, tt := range tests {
		t.Run("runMain/"+tt.name, func(t *testing.T) {
			var result runResult
			var gotErr error
			_, _, _ = captureAll(t, func(out, errOut io.Writer) {
				result, gotErr = runMain(tt.fetcher, "o/r", "1", groupByNone, false, todotype.DefaultPolicy(), out, errOut)
			})
			if gotErr != nil {
				t.Fatalf("runMain() unexpected error = %v", gotErr)
			}
			if result.totalCount != tt.wantTotal {
				t.Fatalf("runMain() totalCount = %d, expected %d (ciFailingCount=%d)", result.totalCount, tt.wantTotal, result.ciFailingCount)
			}
			if result.ciFailingCount != tt.wantCIFailing {
				t.Fatalf("runMain() ciFailingCount = %d, expected %d", result.ciFailingCount, tt.wantCIFailing)
			}
		})

		t.Run("runCount/"+tt.name, func(t *testing.T) {
			var result runResult
			var gotErr error
			_, _, _ = captureAll(t, func(out, errOut io.Writer) {
				result, gotErr = runCount(tt.fetcher, "o/r", "1", todotype.DefaultPolicy(), out, errOut)
			})
			if gotErr != nil {
				t.Fatalf("runCount() unexpected error = %v", gotErr)
			}
			if result.totalCount != tt.wantTotal {
				t.Fatalf("runCount() totalCount = %d, expected %d (ciFailingCount=%d)", result.totalCount, tt.wantTotal, result.ciFailingCount)
			}
			if result.ciFailingCount != tt.wantCIFailing {
				t.Fatalf("runCount() ciFailingCount = %d, expected %d", result.ciFailingCount, tt.wantCIFailing)
			}
		})

		t.Run("runNameOnly/"+tt.name, func(t *testing.T) {
			var result runResult
			var gotErr error
			_, _, _ = captureAll(t, func(out, errOut io.Writer) {
				result, gotErr = runNameOnly(tt.fetcher, "o/r", "1", false, todotype.DefaultPolicy(), out, errOut)
			})
			if gotErr != nil {
				t.Fatalf("runNameOnly() unexpected error = %v", gotErr)
			}
			if result.totalCount != tt.wantTotal {
				t.Fatalf("runNameOnly() totalCount = %d, expected %d (ciFailingCount=%d)", result.totalCount, tt.wantTotal, result.ciFailingCount)
			}
			if result.ciFailingCount != tt.wantCIFailing {
				t.Fatalf("runNameOnly() ciFailingCount = %d, expected %d", result.ciFailingCount, tt.wantCIFailing)
			}
		})
	}
}

func TestRunFunctionsReturnZeroOnError(t *testing.T) {
	checkZero := func(t *testing.T, label string, result runResult) {
		t.Helper()
		if result.totalCount != 0 {
			t.Fatalf("%s totalCount = %d, expected 0", label, result.totalCount)
		}
		if result.ciFailingCount != 0 {
			t.Fatalf("%s ciFailingCount = %d, expected 0", label, result.ciFailingCount)
		}
	}

	t.Run("runMain", func(t *testing.T) {
		fetcher := &stubFetcher{diffErr: errors.New("boom")}
		var result runResult
		var gotErr error
		_, _, _ = captureAll(t, func(out, errOut io.Writer) {
			result, gotErr = runMain(fetcher, "", "", groupByNone, false, todotype.DefaultPolicy(), out, errOut)
		})
		if gotErr == nil {
			t.Fatalf("runMain() expected error, got nil")
		}
		checkZero(t, "runMain()", result)
	})

	t.Run("runCount", func(t *testing.T) {
		fetcher := &stubFetcher{diffErr: errors.New("boom")}
		var result runResult
		var gotErr error
		_, _, _ = captureAll(t, func(out, errOut io.Writer) {
			result, gotErr = runCount(fetcher, "", "", todotype.DefaultPolicy(), out, errOut)
		})
		if gotErr == nil {
			t.Fatalf("runCount() expected error, got nil")
		}
		checkZero(t, "runCount()", result)
	})

	t.Run("runNameOnly", func(t *testing.T) {
		fetcher := &stubFetcher{diffErr: errors.New("boom")}
		var result runResult
		var gotErr error
		_, _, _ = captureAll(t, func(out, errOut io.Writer) {
			result, gotErr = runNameOnly(fetcher, "", "", false, todotype.DefaultPolicy(), out, errOut)
		})
		if gotErr == nil {
			t.Fatalf("runNameOnly() expected error, got nil")
		}
		checkZero(t, "runNameOnly()", result)
	})
}

const pathFilterDiff = `diff --git a/foo.go b/foo.go
index 0000000..1111111 100644
--- a/foo.go
+++ b/foo.go
@@ -1,1 +1,2 @@
 package foo
+// TODO: keep this one
diff --git a/vendor/lib.go b/vendor/lib.go
index 0000000..1111111 100644
--- a/vendor/lib.go
+++ b/vendor/lib.go
@@ -1,1 +1,2 @@
 package lib
+// FIXME: vendored finding
diff --git a/pkg/client.generated.go b/pkg/client.generated.go
index 0000000..1111111 100644
--- a/pkg/client.generated.go
+++ b/pkg/client.generated.go
@@ -1,1 +1,2 @@
 package client
+// BUG: generated finding
`

func TestIgnoredPathsExcludeFromOutput(t *testing.T) {
	fetcher := &stubFetcher{diff: pathFilterDiff}
	matcher, err := pathfilter.NewMatcher([]string{"vendor/**", "**/*.generated.go"})
	if err != nil {
		t.Fatalf("NewMatcher() unexpected error: %v", err)
	}
	policy := todotype.DefaultPolicy().WithSeverity("BUG", todotype.SeverityError).WithPathMatcher(matcher)

	t.Run("default output excludes ignored paths", func(t *testing.T) {
		var result runResult
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			result, err = runMain(fetcher, "o/r", "1", groupByNone, false, policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runMain() unexpected error: %v", err)
		}
		if !strings.Contains(out, "TODO: keep this one") {
			t.Fatalf("output should contain unexcluded TODO: %q", out)
		}
		for _, unwanted := range []string{"vendored finding", "generated finding"} {
			if strings.Contains(out, unwanted) {
				t.Fatalf("output should not contain %q: %q", unwanted, out)
			}
		}
		if result.totalCount != 1 || result.ciFailingCount != 0 {
			t.Fatalf("counts = (%d total, %d CI-failing), want (1, 0)", result.totalCount, result.ciFailingCount)
		}
	})

	t.Run("--count excludes ignored paths", func(t *testing.T) {
		var result runResult
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			result, err = runCount(fetcher, "o/r", "1", policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runCount() unexpected error: %v", err)
		}
		if strings.TrimSpace(out) != "1" {
			t.Fatalf("runCount() output = %q, want %q", out, "1")
		}
		if result.ciFailingCount != 0 {
			t.Fatalf("ciFailingCount = %d, want 0", result.ciFailingCount)
		}
	})

	t.Run("--name-only excludes ignored paths", func(t *testing.T) {
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, err = runNameOnly(fetcher, "o/r", "1", false, policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runNameOnly() unexpected error: %v", err)
		}
		if strings.TrimSpace(out) != "foo.go" {
			t.Fatalf("runNameOnly() output = %q, want only foo.go", out)
		}
	})

	t.Run("group-by file excludes ignored paths", func(t *testing.T) {
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, err = runMain(fetcher, "o/r", "1", groupByFile, false, policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runMain() unexpected error: %v", err)
		}
		if !strings.Contains(out, "foo.go") {
			t.Fatalf("grouped output should contain foo.go: %q", out)
		}
		for _, unwanted := range []string{"vendor/lib.go", "pkg/client.generated.go"} {
			if strings.Contains(out, unwanted) {
				t.Fatalf("grouped output should not contain %q: %q", unwanted, out)
			}
		}
	})

	t.Run("--json excludes ignored paths from count and todos", func(t *testing.T) {
		var result runResult
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			result, err = runJSON(fetcher, "o/r", "1", policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runJSON() unexpected error: %v", err)
		}
		want := `{
  "count": 1,
  "todos": [
    {
      "type": "TODO",
      "severity": "notice",
      "path": "foo.go",
      "line": 2,
      "comment": "// TODO: keep this one"
    }
  ]
}
`
		if out != want {
			t.Fatalf("runJSON() output mismatch\n--- want ---\n%s\n--- got ---\n%s", want, out)
		}
		if result.totalCount != 1 || result.ciFailingCount != 0 {
			t.Fatalf("counts = (%d total, %d CI-failing), want (1, 0)", result.totalCount, result.ciFailingCount)
		}
	})

	t.Run("workflow annotations exclude ignored paths", func(t *testing.T) {
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, err = runMain(fetcher, "o/r", "1", groupByNone, true, policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runMain() unexpected error: %v", err)
		}
		if !strings.Contains(out, "file=foo.go") {
			t.Fatalf("workflow output should contain foo.go annotation: %q", out)
		}
		for _, unwanted := range []string{"file=vendor/lib.go", "file=pkg/client.generated.go"} {
			if strings.Contains(out, unwanted) {
				t.Fatalf("workflow output should not contain %q: %q", unwanted, out)
			}
		}
	})
}

func TestIgnorePathFlag(t *testing.T) {
	t.Run("comma is part of one pattern", func(t *testing.T) {
		f := newIgnorePathFlag()
		if err := f.Set("fixtures/a,b/**"); err != nil {
			t.Fatalf("Set() unexpected error: %v", err)
		}
		if len(f.patterns) != 1 || f.patterns[0] != "fixtures/a,b/**" {
			t.Fatalf("patterns = %v, want one literal comma pattern", f.patterns)
		}
	})

	t.Run("repeatable values accumulate normalized", func(t *testing.T) {
		f := newIgnorePathFlag()
		if err := f.Set("./vendor/**"); err != nil {
			t.Fatalf("Set() unexpected error: %v", err)
		}
		if err := f.Set("docs/examples/"); err != nil {
			t.Fatalf("Set() unexpected error: %v", err)
		}
		want := []string{"vendor/**", "docs/examples/**"}
		if len(f.patterns) != 2 || f.patterns[0] != want[0] || f.patterns[1] != want[1] {
			t.Fatalf("patterns = %v, want %v", f.patterns, want)
		}
	})

	t.Run("invalid pattern rejected", func(t *testing.T) {
		f := newIgnorePathFlag()
		if err := f.Set("**"); err == nil || !strings.Contains(err.Error(), "--ignore-path") {
			t.Fatalf("Set(**) error = %v, want --ignore-path validation error", err)
		}
	})
}

func TestParseCLIArgsIgnorePath(t *testing.T) {
	t.Run("valid repeatable flags parse", func(t *testing.T) {
		var out, errOut bytes.Buffer
		opts, code, done := parseCLIArgs([]string{"--ignore-path", "vendor/**", "--ignore-path=**/*.generated.go"}, &out, &errOut)
		if code != 0 || done {
			t.Fatalf("parseCLIArgs() = code %d done %v, want 0 false", code, done)
		}
		want := []string{"vendor/**", "**/*.generated.go"}
		if len(opts.ignPathFlag.patterns) != 2 || opts.ignPathFlag.patterns[0] != want[0] || opts.ignPathFlag.patterns[1] != want[1] {
			t.Fatalf("ignore paths = %v, want %v", opts.ignPathFlag.patterns, want)
		}
	})

	t.Run("invalid glob fails parsing", func(t *testing.T) {
		var out, errOut bytes.Buffer
		_, code, done := parseCLIArgs([]string{"--ignore-path", "["}, &out, &errOut)
		if code != 1 || !done {
			t.Fatalf("parseCLIArgs() = code %d done %v, want 1 true", code, done)
		}
		if !strings.Contains(errOut.String(), "invalid --ignore-path") {
			t.Fatalf("stderr = %q, want invalid --ignore-path", errOut.String())
		}
	})
}

func TestPrintUsage(t *testing.T) {
	fs := pflag.NewFlagSet("gh pr-todo", pflag.ContinueOnError)
	var (
		repo     string
		nameOnly bool
		isCount  bool
		isJSON   bool
		isHelp   bool
		noCIFail bool
		jsonFile string
		grouping = groupByNone
		sevFlag  = newSeverityFlag()
		ignFlag  = newIgnoreFlag()
	)
	registerFlags(fs, &repo, &nameOnly, &isCount, &isJSON, &jsonFile, &isHelp, &noCIFail, &grouping, sevFlag, ignFlag, newIgnorePathFlag())

	var buf bytes.Buffer
	printUsageTo(&buf, fs)
	out := buf.String()

	if !strings.HasSuffix(out, "\n\n") {
		t.Fatalf("printUsageTo() output should end with a blank line, got tail %q", out[max(0, len(out)-4):])
	}

	wantContain := []string{
		"View TODO-style comments in the PR diff.",
		"USAGE",
		"gh pr-todo [<number> | <url> | <branch>] [flags]",
		"gh pr-todo init [--repo | --global] [--force]",
		"FLAGS",
		"--repo",
		"requires a PR number, URL, or branch argument",
		"Display only names of the files containing TODO-style comments",
		"takes precedence over --count",
		"--name-only",
		"Display only the number of TODO-style comments",
		"--count",
		"Display machine-readable JSON output",
		"--json",
		"Write machine-readable JSON to PATH in addition to the selected stdout output",
		"--json-file",
		"--json-file PATH is additive",
		"--help",
		"--group-by",
		"--severity",
		"--ignore",
		"--ignore-path",
		"--no-ci-fail",
		"ENVIRONMENT",
		"CI",
		"GITHUB_ACTIONS",
		"error-level TODO is found.",
		"By default, no built-in",
		"keyword maps to error-level",
		"OUTPUT MODES",
		"--count takes precedence over --json",
		"SEVERITY OVERRIDES",
		"LEVEL=TYPE[,TYPE...]",
		"workflow annotation levels and CI exits",
		"warning=TODO,HACK",
		"IGNORE PATHS",
		"--ignore-path PATTERN",
		"commas are not separators",
		"CONFIGURATION",
		"Severity overrides, ignored types, and ignored paths can be configured",
		"custom types are detected alongside the built-in markers.",
		"Schema:",
		"severity:",
		"notice|warning|error: [TYPE...]",
		"ignore:",
		"- TYPE",
		"ignore_paths:",
		"- GLOB",
		"Empty lists are allowed and ignored; a type may not appear under multiple severity levels.",
		"user config dir/gh-pr-todo/config.yml",
		".gh-pr-todo.yml",
		".github/gh-pr-todo.yml",
		"remote config replaces global config when found",
		"Group TODO-style comments by: \"file\" or \"type\"",
		"remote default branch config",
		"remote PR base branch config",
		"remote PR head branch config",
		"CLI --severity, --ignore, and --ignore-path flags (highest priority)",
		"Example config:  # .gh-pr-todo.yml",
	}
	for _, want := range wantContain {
		if !strings.Contains(out, want) {
			t.Fatalf("printUsageTo() output = %q, expected to contain %q", out, want)
		}
	}
}

func TestSeverityFlagInvalid(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{name: "no equals sign", value: "warning"},
		{name: "empty level", value: "=TODO"},
		{name: "empty types", value: "warning="},
		{name: "empty type in list", value: "warning=TODO,"},
		{name: "type contains equals after level separator", value: "warning==TODO"},
		{name: "type contains equals in list", value: "warning=TODO=FIXME"},
		{name: "invalid severity", value: "invalid=TODO"},
		{name: "unknown level", value: "critical=TODO"},
		{name: "just equals", value: "="},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSeverityFlag()
			err := s.Set(tt.value)
			if err == nil {
				t.Fatalf("severityFlag.Set(%q) expected error, got nil", tt.value)
			}
		})
	}
}

func TestSeverityFlagParsing(t *testing.T) {
	t.Run("single type", func(t *testing.T) {
		s := newSeverityFlag()
		if err := s.Set("warning=TODO"); err != nil {
			t.Fatalf("Set(warning=TODO) unexpected error: %v", err)
		}
		if got := s.assignments["TODO"]; got != todotype.SeverityWarning {
			t.Fatalf("assignments[TODO] = %q, want %q", got, todotype.SeverityWarning)
		}
	})

	t.Run("multiple types", func(t *testing.T) {
		s := newSeverityFlag()
		if err := s.Set("error=FIXME,BUG"); err != nil {
			t.Fatalf("Set(error=FIXME,BUG) unexpected error: %v", err)
		}
		if got := s.assignments["FIXME"]; got != todotype.SeverityError {
			t.Fatalf("assignments[FIXME] = %q, want %q", got, todotype.SeverityError)
		}
		if got := s.assignments["BUG"]; got != todotype.SeverityError {
			t.Fatalf("assignments[BUG] = %q, want %q", got, todotype.SeverityError)
		}
	})

	t.Run("last wins across repeated flags", func(t *testing.T) {
		s := newSeverityFlag()
		if err := s.Set("warning=TODO"); err != nil {
			t.Fatalf("Set(warning=TODO) unexpected error: %v", err)
		}
		if err := s.Set("error=TODO"); err != nil {
			t.Fatalf("Set(error=TODO) unexpected error: %v", err)
		}
		if got := s.assignments["TODO"]; got != todotype.SeverityError {
			t.Fatalf("assignments[TODO] after last-wins = %q, want %q", got, todotype.SeverityError)
		}
	})

	t.Run("type case normalization", func(t *testing.T) {
		s := newSeverityFlag()
		if err := s.Set("error=fixme"); err != nil {
			t.Fatalf("Set(error=fixme) unexpected error: %v", err)
		}
		if got := s.assignments["FIXME"]; got != todotype.SeverityError {
			t.Fatalf("assignments[FIXME] = %q, want %q", got, todotype.SeverityError)
		}
	})

	t.Run("duplicate types in one flag collapse case-insensitively", func(t *testing.T) {
		s := newSeverityFlag()
		if err := s.Set("warning=todo,TODO"); err != nil {
			t.Fatalf("Set(warning=todo,TODO) unexpected error: %v", err)
		}
		if len(s.assignments) != 1 {
			t.Fatalf("len(assignments) = %d, want 1", len(s.assignments))
		}
		if got := s.assignments["TODO"]; got != todotype.SeverityWarning {
			t.Fatalf("assignments[TODO] = %q, want %q", got, todotype.SeverityWarning)
		}
	})

	t.Run("whitespace trimming", func(t *testing.T) {
		s := newSeverityFlag()
		if err := s.Set("  warning  =  TODO  ,  HACK  "); err != nil {
			t.Fatalf("Set with whitespace unexpected error: %v", err)
		}
		if got := s.assignments["TODO"]; got != todotype.SeverityWarning {
			t.Fatalf("assignments[TODO] with whitespace = %q, want %q", got, todotype.SeverityWarning)
		}
		if got := s.assignments["HACK"]; got != todotype.SeverityWarning {
			t.Fatalf("assignments[HACK] with whitespace = %q, want %q", got, todotype.SeverityWarning)
		}
	})

	t.Run("custom type", func(t *testing.T) {
		s := newSeverityFlag()
		if err := s.Set("warning=PERF"); err != nil {
			t.Fatalf("Set(warning=PERF) unexpected error: %v", err)
		}
		if got := s.assignments["PERF"]; got != todotype.SeverityWarning {
			t.Fatalf("assignments[PERF] = %q, want %q", got, todotype.SeverityWarning)
		}
	})

	t.Run("severity case normalization", func(t *testing.T) {
		s := newSeverityFlag()
		if err := s.Set("WARNING=TODO"); err != nil {
			t.Fatalf("Set(WARNING=TODO) unexpected error: %v", err)
		}
		if got := s.assignments["TODO"]; got != todotype.SeverityWarning {
			t.Fatalf("assignments[TODO] = %q, want %q", got, todotype.SeverityWarning)
		}

		s2 := newSeverityFlag()
		if err := s2.Set("Error=BUG"); err != nil {
			t.Fatalf("Set(Error=BUG) unexpected error: %v", err)
		}
		if got := s2.assignments["BUG"]; got != todotype.SeverityError {
			t.Fatalf("assignments[BUG] = %q, want %q", got, todotype.SeverityError)
		}
	})

	t.Run("invalid input does not mutate existing assignments", func(t *testing.T) {
		s := newSeverityFlag()
		if err := s.Set("warning=TODO"); err != nil {
			t.Fatalf("Set(warning=TODO) unexpected error: %v", err)
		}
		if err := s.Set("error=BUG,=FIXME"); err == nil {
			t.Fatal("Set(error=BUG,=FIXME) expected error, got nil")
		}
		if got := s.assignments["TODO"]; got != todotype.SeverityWarning {
			t.Fatalf("assignments[TODO] after invalid Set = %q, want %q", got, todotype.SeverityWarning)
		}
		if _, ok := s.assignments["BUG"]; ok {
			t.Fatal("assignments[BUG] was added by invalid Set; want no mutation on error")
		}
	})
}

func TestSeverityOverrideAffectsCIFailCount(t *testing.T) {
	fetcher := &stubFetcher{
		diff:  sampleDiff,
		files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
	}

	t.Run("default policy TODO is notice → no CI fail", func(t *testing.T) {
		var result runResult
		var err error
		_, _, _ = captureAll(t, func(out, errOut io.Writer) {
			result, err = runMain(fetcher, "o/r", "1", groupByNone, false, todotype.DefaultPolicy(), out, errOut)
		})
		if err != nil {
			t.Fatalf("runMain() unexpected error = %v", err)
		}
		if result.ciFailingCount != 0 {
			t.Fatalf("ciFailingCount = %d, want 0", result.ciFailingCount)
		}
	})

	t.Run("TODO overridden to error affects all run modes", func(t *testing.T) {
		policy := todotype.DefaultPolicy().WithSeverity("TODO", todotype.SeverityError)

		var result runResult
		var err error
		_, _, _ = captureAll(t, func(out, errOut io.Writer) {
			result, err = runMain(fetcher, "o/r", "1", groupByNone, false, policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runMain() unexpected error = %v", err)
		}
		if result.ciFailingCount != 1 {
			t.Fatalf("runMain() ciFailingCount = %d, want 1 (TODO overridden to error)", result.ciFailingCount)
		}
		if result.totalCount != 1 {
			t.Fatalf("runMain() totalCount = %d, want 1", result.totalCount)
		}

		var countResult runResult
		countOut, countStdout, countStderr := captureAll(t, func(out, errOut io.Writer) {
			countResult, err = runCount(fetcher, "o/r", "1", policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runCount() unexpected error = %v", err)
		}
		assertSilentChannels(t, "runCount()", countStdout, countStderr)
		if strings.TrimSpace(countOut) != "1" {
			t.Fatalf("runCount() output = %q, want %q", countOut, "1")
		}
		if countResult.ciFailingCount != 1 {
			t.Fatalf("runCount() ciFailingCount = %d, want 1 (TODO overridden to error)", countResult.ciFailingCount)
		}

		var nameOnlyResult runResult
		nameOnlyOut, nameOnlyStdout, nameOnlyStderr := captureAll(t, func(out, errOut io.Writer) {
			nameOnlyResult, err = runNameOnly(fetcher, "o/r", "1", false, policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runNameOnly() unexpected error = %v", err)
		}
		assertSilentChannels(t, "runNameOnly()", nameOnlyStdout, nameOnlyStderr)
		if strings.TrimSpace(nameOnlyOut) != "foo.go" {
			t.Fatalf("runNameOnly() output = %q, want %q", nameOnlyOut, "foo.go")
		}
		if nameOnlyResult.ciFailingCount != 1 {
			t.Fatalf("runNameOnly() ciFailingCount = %d, want 1 (TODO overridden to error)", nameOnlyResult.ciFailingCount)
		}
	})

	t.Run("TODO overridden to warning → no CI fail (warning is not error)", func(t *testing.T) {
		policy := todotype.DefaultPolicy().WithSeverity("TODO", todotype.SeverityWarning)
		var result runResult
		var err error
		_, _, _ = captureAll(t, func(out, errOut io.Writer) {
			result, err = runMain(fetcher, "o/r", "1", groupByNone, false, policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runMain() unexpected error = %v", err)
		}
		if result.ciFailingCount != 0 {
			t.Fatalf("ciFailingCount = %d, want 0 (warning should not fail CI)", result.ciFailingCount)
		}
	})

	t.Run("NOTE overridden to error → CI fail count is 1", func(t *testing.T) {
		// NOTE is normally notice-level; override to error to trigger CI fail.
		fetcher := &stubFetcher{
			diff:  noteOnlyDiff,
			files: map[string][]byte{"note.go": []byte("package note\n// NOTE: important note\n")},
		}

		policy := todotype.DefaultPolicy().WithSeverity("NOTE", todotype.SeverityError)
		var result runResult
		var err error
		_, _, _ = captureAll(t, func(out, errOut io.Writer) {
			result, err = runMain(fetcher, "o/r", "1", groupByNone, false, policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runMain() unexpected error = %v", err)
		}
		if result.ciFailingCount != 1 {
			t.Fatalf("ciFailingCount = %d, want 1 (NOTE overridden to error)", result.ciFailingCount)
		}
		if result.totalCount != 1 {
			t.Fatalf("totalCount = %d, want 1", result.totalCount)
		}
	})
}

func TestSeverityOverrideAffectsWorkflowAnnotation(t *testing.T) {
	fetcher := &stubFetcher{
		diff:  sampleDiff,
		files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
	}

	t.Run("TODO overridden to warning → ::warning annotation", func(t *testing.T) {
		policy := todotype.DefaultPolicy().WithSeverity("TODO", todotype.SeverityWarning)
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, _ = runMain(fetcher, "o/r", "1", groupByNone, true, policy, out, errOut)
		})
		wantLine := "::warning file=foo.go,line=2,title=TODO::// TODO: add bar"
		if !strings.Contains(out, wantLine) {
			t.Fatalf("runMain output = %q, expected to contain %q", out, wantLine)
		}
		if strings.Contains(out, "::notice ") {
			t.Fatalf("runMain output should not contain ::notice with warning override: %q", out)
		}
	})

	t.Run("TODO overridden to error → ::error annotation", func(t *testing.T) {
		policy := todotype.DefaultPolicy().WithSeverity("TODO", todotype.SeverityError)
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, _ = runMain(fetcher, "o/r", "1", groupByNone, true, policy, out, errOut)
		})
		wantLine := "::error file=foo.go,line=2,title=TODO::// TODO: add bar"
		if !strings.Contains(out, wantLine) {
			t.Fatalf("runMain output = %q, expected to contain %q", out, wantLine)
		}
	})
}

// Mixed diff with both TODO and NOTE on added lines.
const mixedDiff = `diff --git a/foo.go b/foo.go
index 0000000..1111111 100644
--- a/foo.go
+++ b/foo.go
@@ -1,1 +1,3 @@
 package foo
+// TODO: add bar
+// NOTE: important note
`

func TestIgnoreFlagInvalid(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{name: "empty type", value: "NOTE,"},
		{name: "type contains equals", value: "NOTE=FIXME"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newIgnoreFlag()
			err := f.Set(tt.value)
			if err == nil {
				t.Fatalf("ignoreFlag.Set(%q) expected error, got nil", tt.value)
			}
		})
	}
}

func TestIgnoreFlagParsing(t *testing.T) {
	t.Run("single type", func(t *testing.T) {
		f := newIgnoreFlag()
		if err := f.Set("NOTE"); err != nil {
			t.Fatalf("Set(NOTE) unexpected error: %v", err)
		}
		if len(f.types) != 1 || f.types[0] != "NOTE" {
			t.Fatalf("types = %v, want [NOTE]", f.types)
		}
	})

	t.Run("multiple types", func(t *testing.T) {
		f := newIgnoreFlag()
		if err := f.Set("NOTE,HACK"); err != nil {
			t.Fatalf("Set(NOTE,HACK) unexpected error: %v", err)
		}
		want := []string{"NOTE", "HACK"}
		if len(f.types) != 2 || f.types[0] != "NOTE" || f.types[1] != "HACK" {
			t.Fatalf("types = %v, want %v", f.types, want)
		}
	})

	t.Run("repeated flags accumulate", func(t *testing.T) {
		f := newIgnoreFlag()
		if err := f.Set("NOTE"); err != nil {
			t.Fatalf("Set(NOTE) unexpected error: %v", err)
		}
		if err := f.Set("HACK"); err != nil {
			t.Fatalf("Set(HACK) unexpected error: %v", err)
		}
		want := []string{"NOTE", "HACK"}
		if len(f.types) != 2 || f.types[0] != "NOTE" || f.types[1] != "HACK" {
			t.Fatalf("types = %v, want %v", f.types, want)
		}
	})

	t.Run("case normalization", func(t *testing.T) {
		f := newIgnoreFlag()
		if err := f.Set("note"); err != nil {
			t.Fatalf("Set(note) unexpected error: %v", err)
		}
		if len(f.types) != 1 || f.types[0] != "NOTE" {
			t.Fatalf("types = %v, want [NOTE]", f.types)
		}
	})

	t.Run("whitespace trimming", func(t *testing.T) {
		f := newIgnoreFlag()
		if err := f.Set("  NOTE  ,  HACK  "); err != nil {
			t.Fatalf("Set with whitespace unexpected error: %v", err)
		}
		want := []string{"NOTE", "HACK"}
		if len(f.types) != 2 || f.types[0] != "NOTE" || f.types[1] != "HACK" {
			t.Fatalf("types = %v, want %v", f.types, want)
		}
	})
}

func TestIgnoredTypesExcludeFromOutput(t *testing.T) {
	mixedFetcher := &stubFetcher{
		diff: mixedDiff,
		files: map[string][]byte{
			"foo.go": []byte("package foo\n// TODO: add bar\n// NOTE: important note\n"),
		},
	}

	ignoreNOTE := todotype.DefaultPolicy().WithIgnoredTypes([]string{"NOTE"})

	t.Run("default output excludes ignored NOTE", func(t *testing.T) {
		var result runResult
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			result, err = runMain(mixedFetcher, "o/r", "1", groupByNone, false, ignoreNOTE, out, errOut)
		})
		if err != nil {
			t.Fatalf("runMain() unexpected error: %v", err)
		}
		if strings.Contains(out, "NOTE") {
			t.Fatalf("output should not contain NOTE when ignored: %q", out)
		}
		if !strings.Contains(out, "TODO: add bar") {
			t.Fatalf("output should contain TODO: %q", out)
		}
		if result.totalCount != 1 {
			t.Fatalf("totalCount = %d, want 1 (only TODO)", result.totalCount)
		}
	})

	t.Run("--count excludes ignored NOTE", func(t *testing.T) {
		var result runResult
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			result, err = runCount(mixedFetcher, "o/r", "1", ignoreNOTE, out, errOut)
		})
		if err != nil {
			t.Fatalf("runCount() unexpected error: %v", err)
		}
		if strings.TrimSpace(out) != "1" {
			t.Fatalf("runCount() output = %q, want %q", out, "1")
		}
		if result.totalCount != 1 {
			t.Fatalf("totalCount = %d, want 1", result.totalCount)
		}
	})

	t.Run("--name-only excludes ignored NOTE", func(t *testing.T) {
		// Both markers are in foo.go, so file should still appear
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, err = runNameOnly(mixedFetcher, "o/r", "1", false, ignoreNOTE, out, errOut)
		})
		if err != nil {
			t.Fatalf("runNameOnly() unexpected error: %v", err)
		}
		if strings.TrimSpace(out) != "foo.go" {
			t.Fatalf("runNameOnly() output = %q, want %q", out, "foo.go")
		}
	})

	t.Run("group-by type excludes ignored NOTE", func(t *testing.T) {
		var result runResult
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			result, err = runMain(mixedFetcher, "o/r", "1", groupByType, false, ignoreNOTE, out, errOut)
		})
		if err != nil {
			t.Fatalf("runMain() unexpected error: %v", err)
		}
		if strings.Contains(out, "[NOTE]") {
			t.Fatalf("group-by output should not contain [NOTE] section: %q", out)
		}
		if !strings.Contains(out, "[TODO]") {
			t.Fatalf("group-by output should contain [TODO] section: %q", out)
		}
		if result.totalCount != 1 {
			t.Fatalf("totalCount = %d, want 1", result.totalCount)
		}
	})

	t.Run("workflow annotations exclude ignored NOTE", func(t *testing.T) {
		var err error
		out, _, _ := captureAll(t, func(out, errOut io.Writer) {
			_, err = runMain(mixedFetcher, "o/r", "1", groupByNone, true, ignoreNOTE, out, errOut)
		})
		if err != nil {
			t.Fatalf("runMain() unexpected error: %v", err)
		}
		if strings.Contains(out, "::notice file=foo.go,line=3,title=NOTE") {
			t.Fatalf("workflow output should not contain NOTE annotation: %q", out)
		}
		if !strings.Contains(out, "::notice file=foo.go,line=2,title=TODO") {
			t.Fatalf("workflow output should contain TODO annotation: %q", out)
		}
	})

	t.Run("CI failure count excludes ignored types", func(t *testing.T) {
		// NOTE overridden to error would normally fail CI, but if NOTE is ignored it should not
		policy := todotype.DefaultPolicy().WithSeverity("NOTE", todotype.SeverityError).WithIgnoredTypes([]string{"NOTE"})
		var result runResult
		var err error
		_, _, _ = captureAll(t, func(out, errOut io.Writer) {
			result, err = runMain(mixedFetcher, "o/r", "1", groupByNone, false, policy, out, errOut)
		})
		if err != nil {
			t.Fatalf("runMain() unexpected error: %v", err)
		}
		if result.ciFailingCount != 0 {
			t.Fatalf("ciFailingCount = %d, want 0 (NOTE ignored overrides error severity)", result.ciFailingCount)
		}
		// TODO should still be detected
		if result.totalCount != 1 {
			t.Fatalf("totalCount = %d, want 1 (only TODO)", result.totalCount)
		}
	})
}

func TestExecuteInitHelp(t *testing.T) {
	t.Parallel()

	var out, errOut bytes.Buffer
	code := execute([]string{"init", "--help"}, strings.NewReader(""), &out, &errOut)
	if code != 0 {
		t.Fatalf("execute(init --help) code = %d, want 0", code)
	}
	if errOut.Len() != 0 {
		t.Fatalf("execute(init --help) stderr = %q, want empty", errOut.String())
	}
	if !strings.Contains(out.String(), "gh pr-todo init [--repo | --global] [--force]") {
		t.Fatalf("execute(init --help) output = %q, want init usage", out.String())
	}
}

func TestExecuteParseError(t *testing.T) {
	t.Parallel()

	var out, errOut bytes.Buffer
	code := execute([]string{"--unknown-flag"}, strings.NewReader(""), &out, &errOut)
	if code != 1 {
		t.Fatalf("execute(--unknown-flag) code = %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Fatalf("execute(--unknown-flag) output = %q, want empty", out.String())
	}
	if !strings.Contains(errOut.String(), "unknown flag: --unknown-flag") {
		t.Fatalf("execute(--unknown-flag) stderr = %q, want parse error", errOut.String())
	}
}

func TestParseCLIArgs(t *testing.T) {

	tests := []struct {
		name           string
		args           []string
		wantCode       int
		wantDone       bool
		wantOutEmpty   bool
		wantErrEmpty   bool
		wantOutContain []string
		wantErrContain []string
		wantRepo       string
		wantPR         string
		wantCount      bool
		wantJSON       bool
		wantJSONFile   string
	}{
		{
			name:         "explicit --help writes usage to stdout",
			args:         []string{"--help"},
			wantCode:     0,
			wantDone:     true,
			wantErrEmpty: true,
			wantOutContain: []string{
				"View TODO-style comments in the PR diff.",
				"USAGE",
			},
		},
		{
			name:         "explicit -h writes usage to stdout",
			args:         []string{"-h"},
			wantCode:     0,
			wantDone:     true,
			wantErrEmpty: true,
			wantOutContain: []string{
				"View TODO-style comments in the PR diff.",
				"USAGE",
			},
		},
		{
			name:         "--repo with --help writes usage to stdout",
			args:         []string{"--repo", "Suree33/gh-pr-todo", "--help"},
			wantCode:     0,
			wantDone:     true,
			wantErrEmpty: true,
			wantOutContain: []string{
				"View TODO-style comments in the PR diff.",
				"USAGE",
			},
		},
		{
			name:         "--count --repo without PR writes error and usage to stderr",
			args:         []string{"--count", "--repo", "Suree33/gh-pr-todo"},
			wantCode:     1,
			wantDone:     true,
			wantOutEmpty: true,
			wantErrContain: []string{
				"✗ PR number, branch, or URL required when specifying repository",
				"USAGE",
			},
		},
		{
			name:         "--name-only --repo without PR writes error and usage to stderr",
			args:         []string{"--name-only", "--repo", "Suree33/gh-pr-todo"},
			wantCode:     1,
			wantDone:     true,
			wantOutEmpty: true,
			wantErrContain: []string{
				"✗ PR number, branch, or URL required when specifying repository",
				"USAGE",
			},
		},
		{
			name:         "too many positional arguments writes error and usage to stderr",
			args:         []string{"1", "2"},
			wantCode:     1,
			wantDone:     true,
			wantOutEmpty: true,
			wantErrContain: []string{
				"✗ Too many arguments",
				"USAGE",
			},
		},
		{
			name:         "--count with too many arguments writes error and usage to stderr",
			args:         []string{"--count", "1", "2"},
			wantCode:     1,
			wantDone:     true,
			wantOutEmpty: true,
			wantErrContain: []string{
				"✗ Too many arguments",
				"USAGE",
			},
		},
		{
			name:         "unknown flag writes error to stderr",
			args:         []string{"--unknown-flag"},
			wantCode:     1,
			wantDone:     true,
			wantOutEmpty: true,
			wantErrContain: []string{
				"unknown flag: --unknown-flag",
			},
		},
		{
			name:         "valid --count with --repo and PR number parses cleanly",
			args:         []string{"--count", "--repo", "Suree33/gh-pr-todo", "123"},
			wantCode:     0,
			wantDone:     false,
			wantOutEmpty: true,
			wantErrEmpty: true,
			wantRepo:     "Suree33/gh-pr-todo",
			wantPR:       "123",
			wantCount:    true,
		},
		{
			name:         "valid --json parses cleanly",
			args:         []string{"--json", "123"},
			wantCode:     0,
			wantDone:     false,
			wantOutEmpty: true,
			wantErrEmpty: true,
			wantPR:       "123",
			wantJSON:     true,
		},
		{
			name:         "valid --json-file parses cleanly",
			args:         []string{"--json-file", "result.json", "123"},
			wantCode:     0,
			wantDone:     false,
			wantOutEmpty: true,
			wantErrEmpty: true,
			wantPR:       "123",
			wantJSONFile: "result.json",
		},
		{
			name:         "empty --json-file path fails parsing",
			args:         []string{"--json-file=", "123"},
			wantCode:     1,
			wantDone:     true,
			wantOutEmpty: true,
			wantErrContain: []string{
				"invalid --json-file: file path is empty",
			},
		},
		{
			name:         "valid no arguments parses cleanly",
			args:         nil,
			wantCode:     0,
			wantDone:     false,
			wantOutEmpty: true,
			wantErrEmpty: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			opts, code, done := parseCLIArgs(tt.args, &out, &errOut)

			if code != tt.wantCode {
				t.Fatalf("parseCLIArgs() code = %d, want %d", code, tt.wantCode)
			}
			if done != tt.wantDone {
				t.Fatalf("parseCLIArgs() done = %v, want %v", done, tt.wantDone)
			}
			if tt.wantOutEmpty && out.Len() != 0 {
				t.Fatalf("parseCLIArgs() stdout = %q, want empty", out.String())
			}
			if tt.wantErrEmpty && errOut.Len() != 0 {
				t.Fatalf("parseCLIArgs() stderr = %q, want empty", errOut.String())
			}
			for _, want := range tt.wantOutContain {
				if !strings.Contains(out.String(), want) {
					t.Fatalf("parseCLIArgs() stdout = %q, expected to contain %q", out.String(), want)
				}
			}
			for _, want := range tt.wantErrContain {
				if !strings.Contains(errOut.String(), want) {
					t.Fatalf("parseCLIArgs() stderr = %q, expected to contain %q", errOut.String(), want)
				}
			}
			if !tt.wantDone {
				if opts.repo != tt.wantRepo {
					t.Fatalf("opts.repo = %q, want %q", opts.repo, tt.wantRepo)
				}
				if opts.pr != tt.wantPR {
					t.Fatalf("opts.pr = %q, want %q", opts.pr, tt.wantPR)
				}
				if opts.isCount != tt.wantCount {
					t.Fatalf("opts.isCount = %v, want %v", opts.isCount, tt.wantCount)
				}
				if opts.isJSON != tt.wantJSON {
					t.Fatalf("opts.isJSON = %v, want %v", opts.isJSON, tt.wantJSON)
				}
				if opts.jsonFile != tt.wantJSONFile {
					t.Fatalf("opts.jsonFile = %q, want %q", opts.jsonFile, tt.wantJSONFile)
				}
			}
		})
	}
}
