package scan

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Suree33/gh-pr-todo/internal/pathfilter"
	"github.com/Suree33/gh-pr-todo/internal/todotype"
	"github.com/Suree33/gh-pr-todo/pkg/types"
)

type stubSource struct {
	diff             string
	diffWarning      string
	diffErr          error
	files            map[string][]byte
	filesErr         error
	gotPaths         []string
	fetchFilesCalled bool
}

func (s *stubSource) FetchDiff() (string, string, error) {
	return s.diff, s.diffWarning, s.diffErr
}

func (s *stubSource) FetchFilesAtPRHead(paths []string) (map[string][]byte, error) {
	s.fetchFilesCalled = true
	s.gotPaths = append([]string(nil), paths...)
	return s.files, s.filesErr
}

const sampleDiff = `diff --git a/foo.go b/foo.go
index 0000000..1111111 100644
--- a/foo.go
+++ b/foo.go
@@ -1,1 +1,2 @@
 package foo
+// TODO: add bar
`

func defaultScanPolicy() todotype.Policy {
	return todotype.DefaultPolicy()
}

func scanPolicy(types ...string) todotype.Policy {
	overrides := make(map[string]todotype.Severity, len(types))
	for _, todoType := range types {
		overrides[todoType] = todotype.SeverityNotice
	}
	return todotype.DefaultPolicy().WithSeverities(overrides)
}

func TestCollectFetchDiffError(t *testing.T) {
	t.Parallel()

	source := &stubSource{diffErr: errors.New("diff failed")}
	reported := false
	result, err := Collect(source, defaultScanPolicy(), ReportFunc(func(Result) {
		reported = true
	}))
	if err == nil || err.Error() != "diff failed" {
		t.Fatalf("Collect() error = %v, expected diff failed", err)
	}
	if len(result.TODOs) != 0 {
		t.Fatalf("Collect() TODOs = %v, expected none", result.TODOs)
	}
	if source.fetchFilesCalled {
		t.Fatal("FetchFilesAtPRHead() called after FetchDiff failure")
	}
	if reported {
		t.Fatal("reporter called after FetchDiff failure")
	}
}

func TestCollectOrchestratesSourceDiffDetectAndReport(t *testing.T) {
	t.Parallel()

	source := &stubSource{
		diff:  sampleDiff,
		files: map[string][]byte{"foo.go": []byte("package foo\n// TODO: add bar\n")},
	}
	var reported Result
	result, err := Collect(source, defaultScanPolicy(), ReportFunc(func(r Result) {
		reported = r
	}))
	if err != nil {
		t.Fatalf("Collect() unexpected error = %v", err)
	}
	wantTODOs := []types.TODO{{Filename: "foo.go", Line: 2, Comment: "// TODO: add bar", Type: "TODO"}}
	if !reflect.DeepEqual(result.TODOs, wantTODOs) {
		t.Fatalf("Collect() TODOs = %#v, expected %#v", result.TODOs, wantTODOs)
	}
	if !reflect.DeepEqual(reported, result) {
		t.Fatalf("reported result = %#v, expected %#v", reported, result)
	}
	if !reflect.DeepEqual(source.gotPaths, []string{"foo.go"}) {
		t.Fatalf("content paths = %v, expected [foo.go]", source.gotPaths)
	}
}

func TestCollectContentErrorReturnsWarningAndFallsBack(t *testing.T) {
	t.Parallel()

	source := &stubSource{
		diff:     sampleDiff,
		filesErr: errors.New("contents failed"),
	}
	result, err := Collect(source, defaultScanPolicy(), nil)
	if err != nil {
		t.Fatalf("Collect() unexpected error = %v", err)
	}
	if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "Warning: could not fetch changed file contents") || !strings.Contains(result.Warnings[0], "contents failed") {
		t.Fatalf("Collect() warnings = %v", result.Warnings)
	}
	wantTODOs := []types.TODO{{Filename: "foo.go", Line: 2, Comment: "// TODO: add bar", Type: "TODO"}}
	if !reflect.DeepEqual(result.TODOs, wantTODOs) {
		t.Fatalf("Collect() TODOs = %#v, expected %#v", result.TODOs, wantTODOs)
	}
}

func TestCollectDiffWarning(t *testing.T) {
	t.Parallel()

	source := &stubSource{diff: sampleDiff, diffWarning: "deprecation notice"}
	result, err := Collect(source, defaultScanPolicy(), nil)
	if err != nil {
		t.Fatalf("Collect() unexpected error = %v", err)
	}
	if !reflect.DeepEqual(result.Warnings, []string{"Warning: deprecation notice"}) {
		t.Fatalf("Collect() warnings = %v", result.Warnings)
	}
}

func TestCollectSelectsOnlySupportedCandidatePaths(t *testing.T) {
	t.Parallel()

	diffOutput := `diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -1 +1,2 @@
 package main
+// TODO: implement
diff --git a/config.xyz b/config.xyz
--- a/config.xyz
+++ b/config.xyz
@@ -1 +1,2 @@
 setting: value
+# TODO: update setting
diff --git a/security.go b/security.go
--- a/security.go
+++ b/security.go
@@ -1 +1,2 @@
 package security
+// SECURITY: review
`
	source := &stubSource{diff: diffOutput, files: map[string][]byte{}}
	_, err := Collect(source, scanPolicy("TODO", "SECURITY"), nil)
	if err != nil {
		t.Fatalf("Collect() unexpected error = %v", err)
	}
	wantPaths := []string{"main.go", "security.go"}
	if !reflect.DeepEqual(source.gotPaths, wantPaths) {
		t.Fatalf("content paths = %v, expected %v", source.gotPaths, wantPaths)
	}
}

func TestCollectDetectsBlockCommentContinuation(t *testing.T) {
	t.Parallel()

	diffOutput := `diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -1,1 +1,4 @@
 package main
+/*
+ * TODO: continuation task
+ */
`
	source := &stubSource{
		diff:  diffOutput,
		files: map[string][]byte{"main.go": []byte("package main\n/*\n * TODO: continuation task\n */\n")},
	}
	result, err := Collect(source, defaultScanPolicy(), nil)
	if err != nil {
		t.Fatalf("Collect() unexpected error = %v", err)
	}
	if !reflect.DeepEqual(source.gotPaths, []string{"main.go"}) {
		t.Fatalf("content paths = %v, expected [main.go]", source.gotPaths)
	}
	want := []types.TODO{{Filename: "main.go", Line: 3, Comment: "* TODO: continuation task", Type: "TODO"}}
	if !reflect.DeepEqual(result.TODOs, want) {
		t.Fatalf("Collect() TODOs = %#v, expected %#v", result.TODOs, want)
	}
}

func TestCollectCustomMarkerDetection(t *testing.T) {
	t.Parallel()

	diffOutput := `diff --git a/security.go b/security.go
--- a/security.go
+++ b/security.go
@@ -1 +1,2 @@
 package security
+// SECURITY: review token handling
`
	source := &stubSource{
		diff:  diffOutput,
		files: map[string][]byte{"security.go": []byte("package security\n// SECURITY: review token handling\n")},
	}
	result, err := Collect(source, scanPolicy("TODO", "SECURITY"), nil)
	if err != nil {
		t.Fatalf("Collect() unexpected error = %v", err)
	}
	want := []types.TODO{{Filename: "security.go", Line: 2, Comment: "// SECURITY: review token handling", Type: "SECURITY"}}
	if !reflect.DeepEqual(result.TODOs, want) {
		t.Fatalf("Collect() TODOs = %#v, expected %#v", result.TODOs, want)
	}
}

func TestCollectWithoutCandidateMarkersPassesNoPaths(t *testing.T) {
	t.Parallel()

	diffOutput := `diff --git a/config.xyz b/config.xyz
--- a/config.xyz
+++ b/config.xyz
@@ -1 +1,2 @@
 setting: value
+# TODO: update setting
`
	source := &stubSource{diff: diffOutput, files: map[string][]byte{}}
	result, err := Collect(source, defaultScanPolicy(), nil)
	if err != nil {
		t.Fatalf("Collect() unexpected error = %v", err)
	}
	if len(source.gotPaths) != 0 {
		t.Fatalf("content paths = %v, expected none", source.gotPaths)
	}
	want := []types.TODO{{Filename: "config.xyz", Line: 2, Comment: "# TODO: update setting", Type: "TODO"}}
	if !reflect.DeepEqual(result.TODOs, want) {
		t.Fatalf("Collect() TODOs = %#v, expected %#v", result.TODOs, want)
	}
}

func TestCollectFetchesContentForAddedPlusPlusPlusLine(t *testing.T) {
	t.Parallel()

	diffOutput := `diff --git a/main.cpp b/main.cpp
--- a/main.cpp
+++ b/main.cpp
@@ -0,0 +1 @@
+++ b/foo; // TODO: candidate
`
	source := &stubSource{
		diff:  diffOutput,
		files: map[string][]byte{"main.cpp": []byte("++ b/foo; // TODO: candidate\n")},
	}
	result, err := Collect(source, defaultScanPolicy(), nil)
	if err != nil {
		t.Fatalf("Collect() unexpected error = %v", err)
	}
	if !reflect.DeepEqual(source.gotPaths, []string{"main.cpp"}) {
		t.Fatalf("content paths = %v, expected [main.cpp]", source.gotPaths)
	}
	want := []types.TODO{{Filename: "main.cpp", Line: 1, Comment: "// TODO: candidate", Type: "TODO"}}
	if !reflect.DeepEqual(result.TODOs, want) {
		t.Fatalf("Collect() TODOs = %#v, expected %#v", result.TODOs, want)
	}
}

func TestCollectFiltersExcludedPathsBeforeReporting(t *testing.T) {
	t.Parallel()

	diffOutput := `diff --git a/foo.go b/foo.go
--- a/foo.go
+++ b/foo.go
@@ -1 +1,2 @@
 package foo
+// TODO: keep this one
diff --git a/vendor/lib.go b/vendor/lib.go
--- a/vendor/lib.go
+++ b/vendor/lib.go
@@ -1 +1,2 @@
 package lib
+// FIXME: vendored finding
`
	matcher, err := pathfilter.NewMatcher([]string{"vendor/**"})
	if err != nil {
		t.Fatalf("NewMatcher() unexpected error: %v", err)
	}
	policy := defaultScanPolicy().WithPathMatcher(matcher)
	source := &stubSource{diff: diffOutput, files: map[string][]byte{}}
	var reported Result
	result, err := Collect(source, policy, ReportFunc(func(r Result) {
		reported = r
	}))
	if err != nil {
		t.Fatalf("Collect() unexpected error = %v", err)
	}
	want := []types.TODO{{Filename: "foo.go", Line: 2, Comment: "// TODO: keep this one", Type: "TODO"}}
	if !reflect.DeepEqual(result.TODOs, want) {
		t.Fatalf("Collect() TODOs = %#v, expected %#v", result.TODOs, want)
	}
	if !reflect.DeepEqual(reported.TODOs, want) {
		t.Fatalf("reported TODOs = %#v, expected %#v", reported.TODOs, want)
	}
}
