package github

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Suree33/gh-pr-todo/internal/config"
	"github.com/cli/go-gh/v2/pkg/api"
)

const (
	testBaseSHA = "1111111111111111111111111111111111111111"
	testHeadSHA = "2222222222222222222222222222222222222222"
)

func testPRMetaJSON(headRepo string) string {
	return fmt.Sprintf(`{"baseRefName":"main","baseRefOid":%q,"headRefOid":%q,"headRepository":{"nameWithOwner":%q}}`, testBaseSHA, testHeadSHA, headRepo)
}

func testRepoMetaJSON(nameWithOwner, rawURL string) string {
	return fmt.Sprintf(`{"defaultBranchRef":{"name":"main"},"nameWithOwner":%q,"url":%q}`, nameWithOwner, rawURL)
}

func buffers(stdout, stderr string, err error) (bytes.Buffer, bytes.Buffer, error) {
	return *bytes.NewBufferString(stdout), *bytes.NewBufferString(stderr), err
}

func staticSnapshotExec(prJSON, repoJSON string) Option {
	return WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
		if len(args) > 0 {
			switch args[0] {
			case "pr":
				return buffers(prJSON, "", nil)
			case "repo":
				return buffers(repoJSON, "", nil)
			}
		}
		return buffers("", "", fmt.Errorf("unexpected gh call %v", args))
	})
}

// newGHCLIClient returns a client whose in-process GraphQL and diff clients
// cannot be built, so every lookup takes the gh CLI fallback the test scripts.
func newGHCLIClient(options ...Option) *Client {
	unavailable := errors.New("in-process API unavailable")
	return NewClient(append([]Option{
		WithGraphQLClientFactory(func(string) (GraphQLClient, error) { return nil, unavailable }),
		WithDiffClientFactory(func(string) (RESTClient, error) { return nil, unavailable }),
	}, options...)...)
}

// sortedCalls orders gh invocations so tests can compare calls that run
// concurrently, such as `gh pr view` and `gh repo view`.
func sortedCalls(calls [][]string) [][]string {
	sorted := append([][]string(nil), calls...)
	sort.Slice(sorted, func(i, j int) bool {
		return strings.Join(sorted[i], "\x00") < strings.Join(sorted[j], "\x00")
	})
	return sorted
}

func recordingSnapshotExec(calls *[][]string, prJSON, repoJSON, apiOut, apiErrOut string, apiErr error) Option {
	var mu sync.Mutex
	return WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
		mu.Lock()
		*calls = append(*calls, append([]string(nil), args...))
		mu.Unlock()
		if len(args) == 0 {
			return buffers("", "", fmt.Errorf("unexpected empty gh call"))
		}
		switch args[0] {
		case "pr":
			return buffers(prJSON, "", nil)
		case "repo":
			return buffers(repoJSON, "", nil)
		case "api":
			return buffers(apiOut, apiErrOut, apiErr)
		default:
			return buffers("", "", fmt.Errorf("unexpected gh call %v", args))
		}
	})
}

func countExecCalls(calls [][]string, prefix string) int {
	count := 0
	for _, call := range calls {
		if len(call) > 0 && call[0] == prefix {
			count++
		}
	}
	return count
}

func TestNewClient(t *testing.T) {
	t.Parallel()
	if NewClient() == nil {
		t.Fatal("NewClient() = nil, expected non-nil")
	}
}

func TestPRMetaHeadRepositoryNameWithOwner(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		payload  string
		expected string
	}{
		{
			name: "uses nameWithOwner from gh pr view payload",
			payload: `{
				"headRefOid": "b93811e17d1cb86894fc3196f00be046d483b26e",
				"headRepository": {
					"id": "R_kgDOPgbooQ",
					"name": "gh-pr-todo",
					"nameWithOwner": "Suree33/gh-pr-todo"
				}
			}`,
			expected: "Suree33/gh-pr-todo",
		},
		{
			name: "falls back to owner and name",
			payload: `{
				"headRefOid": "b93811e17d1cb86894fc3196f00be046d483b26e",
				"headRepository": {
					"name": "gh-pr-todo",
					"owner": {
						"login": "Suree33"
					}
				}
			}`,
			expected: "Suree33/gh-pr-todo",
		},
		{
			name: "returns empty when owner login missing",
			payload: `{
				"headRepository": {
					"name": "gh-pr-todo"
				}
			}`,
			expected: "",
		},
		{
			name: "returns empty when name missing",
			payload: `{
				"headRepository": {
					"owner": {"login": "Suree33"}
				}
			}`,
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var meta prMeta
			if err := json.Unmarshal([]byte(tt.payload), &meta); err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}

			if got := meta.headRepositoryNameWithOwner(); got != tt.expected {
				t.Fatalf("headRepositoryNameWithOwner() = %q, expected %q", got, tt.expected)
			}
		})
	}
}

type fakeRESTRequest struct {
	method string
	path   string
}

type fakeRESTClient struct {
	mu       sync.Mutex
	requests []fakeRESTRequest
	handler  func(method, path string) (*http.Response, error)
}

func (f *fakeRESTClient) Request(method, path string, _ io.Reader) (*http.Response, error) {
	f.mu.Lock()
	f.requests = append(f.requests, fakeRESTRequest{method: method, path: path})
	f.mu.Unlock()
	return f.handler(method, path)
}

func (f *fakeRESTClient) requestsSnapshot() []fakeRESTRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeRESTRequest(nil), f.requests...)
}

type trackingBody struct {
	*bytes.Reader
	closed atomic.Bool
}

func (b *trackingBody) Close() error {
	b.closed.Store(true)
	return nil
}

func newRESTResponse(data []byte) (*http.Response, *trackingBody) {
	body := &trackingBody{Reader: bytes.NewReader(data)}
	return &http.Response{StatusCode: http.StatusOK, Body: body}, body
}

func restHTTPError(status int, message string) error {
	return &api.HTTPError{StatusCode: status, Message: message}
}

func TestSnapshotRemoteConfigRefs(t *testing.T) {
	t.Parallel()
	var calls [][]string
	prJSON := testPRMetaJSON("fork/repo")
	repoJSON := testRepoMetaJSON("owner/repo", "https://github.example.com/owner/repo")
	execOption := recordingSnapshotExec(&calls, prJSON, repoJSON, "", "", nil)

	snapshot := newGHCLIClient(execOption).NewSnapshot("github.example.com/owner/repo", "42")
	refs, err := snapshot.FetchRemoteConfigRefs()
	if err != nil {
		t.Fatalf("FetchRemoteConfigRefs() unexpected error: %v", err)
	}
	again, err := snapshot.FetchRemoteConfigRefs()
	if err != nil {
		t.Fatalf("FetchRemoteConfigRefs() second call unexpected error: %v", err)
	}
	if !reflect.DeepEqual(again, refs) {
		t.Fatalf("FetchRemoteConfigRefs() second refs = %+v, expected %+v", again, refs)
	}

	wantCalls := [][]string{
		{"pr", "view", "--json", "baseRefName,baseRefOid,headRefOid,headRepository,headRepositoryOwner", "-R", "github.example.com/owner/repo", "42"},
		{"repo", "view", "github.example.com/owner/repo", "--json", "defaultBranchRef,nameWithOwner,url"},
	}
	if !reflect.DeepEqual(sortedCalls(calls), wantCalls) {
		t.Fatalf("ghExec calls = %v, expected %v", calls, wantCalls)
	}
	if refs.DefaultRepo != "github.example.com/owner/repo" || refs.BaseRepo != "github.example.com/owner/repo" || refs.HeadRepo != "github.example.com/fork/repo" {
		t.Fatalf("refs repos = default %q base %q head %q", refs.DefaultRepo, refs.BaseRepo, refs.HeadRepo)
	}
	if refs.DefaultBranchRef != "main" || refs.BaseRefOid != testBaseSHA || refs.HeadRefOid != testHeadSHA {
		t.Fatalf("refs = %+v", refs)
	}
}

func TestSnapshotRemoteConfigRefsOlderGH(t *testing.T) {
	t.Parallel()
	prJSON := fmt.Sprintf(`{"baseRefName":"main","baseRefOid":%q,"headRefOid":%q,"headRepository":{"id":"R_123","name":"repo"},"headRepositoryOwner":{"login":"fork"}}`, testBaseSHA, testHeadSHA)
	repoJSON := testRepoMetaJSON("owner/repo", "https://github.example.com/owner/repo")
	execOption := staticSnapshotExec(prJSON, repoJSON)

	refs, err := newGHCLIClient(execOption).NewSnapshot("github.example.com/owner/repo", "42").FetchRemoteConfigRefs()
	if err != nil {
		t.Fatalf("FetchRemoteConfigRefs() unexpected error: %v", err)
	}
	if refs.HeadRepo != "github.example.com/fork/repo" || refs.HeadRefOid != testHeadSHA {
		t.Fatalf("head repo = %q, head ref = %q; want github.example.com/fork/repo at %s", refs.HeadRepo, refs.HeadRefOid, testHeadSHA)
	}
}

func TestSnapshotHost(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		repo    string
		repoURL string
		want    string
	}{
		{name: "host-qualified target wins", repo: "github.example.com/owner/repo", repoURL: "https://other.example.com/owner/repo", want: "github.example.com"},
		{name: "repository URL supplies enterprise host", repoURL: "https://github.example.com/owner/repo", want: "github.example.com"},
		{name: "github.com target normalizes to default host", repo: "github.com/owner/repo", want: ""},
		{name: "github.com URL normalizes to default host", repoURL: "https://github.com/owner/repo", want: ""},
		{name: "empty input stays default host", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := snapshotHost(tt.repo, tt.repoURL); got != tt.want {
				t.Fatalf("snapshotHost() = %q, expected %q", got, tt.want)
			}
		})
	}
}

func TestSnapshotMetadataErrors(t *testing.T) {
	t.Parallel()
	validPR := testPRMetaJSON("owner/repo")
	validRepo := testRepoMetaJSON("owner/repo", "https://github.com/owner/repo")
	tests := []struct {
		name         string
		exec         ExecFunc
		wantContains string
	}{
		{
			name: "returns pr view exec error",
			exec: func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
				return buffers("", "", errors.New("boom"))
			},
			wantContains: "boom",
		},
		{
			name: "invalid pr json",
			exec: func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
				if args[0] == "pr" {
					return buffers("not-json", "", nil)
				}
				return buffers(validRepo, "", nil)
			},
			wantContains: "invalid character",
		},
		{
			name: "returns repo view exec error",
			exec: func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
				if args[0] == "pr" {
					return buffers(validPR, "", nil)
				}
				return buffers("", "", errors.New("repo boom"))
			},
			wantContains: "repo boom",
		},
		{
			name: "invalid repo json",
			exec: func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
				if args[0] == "pr" {
					return buffers(validPR, "", nil)
				}
				return buffers("not-json", "", nil)
			},
			wantContains: "invalid character",
		},
		{
			name: "empty meta reports missing head",
			exec: func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
				if args[0] == "pr" {
					return buffers(`{}`, "", nil)
				}
				return buffers(validRepo, "", nil)
			},
			wantContains: "could not determine PR head",
		},
		{
			name: "missing base revision",
			exec: func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
				if args[0] == "pr" {
					return buffers(fmt.Sprintf(`{"headRefOid":%q,"headRepository":{"nameWithOwner":"owner/repo"}}`, testHeadSHA), "", nil)
				}
				return buffers(validRepo, "", nil)
			},
			wantContains: "could not determine PR base revision",
		},
		{
			name: "missing base repository",
			exec: func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
				if args[0] == "pr" {
					return buffers(validPR, "", nil)
				}
				return buffers(`{"defaultBranchRef":{"name":"main"}}`, "", nil)
			},
			wantContains: "could not determine PR base repository",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			snapshot := newGHCLIClient(WithExec(tt.exec)).NewSnapshot("", "")
			_, err := snapshot.FetchRemoteConfigRefs()
			if err == nil || !strings.Contains(err.Error(), tt.wantContains) {
				t.Fatalf("FetchRemoteConfigRefs() error = %v, expected to contain %q", err, tt.wantContains)
			}
		})
	}
}

func TestSnapshotFetchDiff(t *testing.T) {
	t.Parallel()
	validPR := testPRMetaJSON("owner/repo")
	validRepo := testRepoMetaJSON("owner/repo", "https://github.com/owner/repo")

	t.Run("success fetches compare diff at pinned revisions", func(t *testing.T) {
		t.Parallel()
		var calls [][]string
		execOption := recordingSnapshotExec(&calls, validPR, validRepo, "diff --git a/x b/x\n", "", nil)
		got, warning, err := newGHCLIClient(execOption).NewSnapshot("", "").FetchDiff()
		if err != nil {
			t.Fatalf("FetchDiff() unexpected error = %v", err)
		}
		if got != "diff --git a/x b/x\n" {
			t.Fatalf("FetchDiff() = %q", got)
		}
		if warning != "" {
			t.Fatalf("FetchDiff() warning = %q, expected empty", warning)
		}
		wantAPI := []string{"api", "-H", "Accept: application/vnd.github.diff", "repos/owner/repo/compare/" + testBaseSHA + "..." + testHeadSHA}
		if len(calls) != 3 || !reflect.DeepEqual(calls[2], wantAPI) {
			t.Fatalf("gh calls = %v, expected third call %v", calls, wantAPI)
		}
	})

	t.Run("enterprise host is used for compare API", func(t *testing.T) {
		t.Parallel()
		enterpriseRepo := testRepoMetaJSON("owner/repo", "https://github.example.com/owner/repo")
		var calls [][]string
		execOption := recordingSnapshotExec(&calls, validPR, enterpriseRepo, "diff", "", nil)
		_, _, err := newGHCLIClient(execOption).NewSnapshot("github.example.com/owner/repo", "42").FetchDiff()
		if err != nil {
			t.Fatalf("FetchDiff() unexpected error = %v", err)
		}
		wantAPI := []string{"api", "--hostname", "github.example.com", "-H", "Accept: application/vnd.github.diff", "repos/owner/repo/compare/" + testBaseSHA + "..." + testHeadSHA}
		if len(calls) != 3 || !reflect.DeepEqual(calls[2], wantAPI) {
			t.Fatalf("gh calls = %v, expected third call %v", calls, wantAPI)
		}
	})

	t.Run("error uses stderr message", func(t *testing.T) {
		t.Parallel()
		var calls [][]string
		execOption := recordingSnapshotExec(&calls, validPR, validRepo, "", "  bad credentials  ", errors.New("exit 1"))
		_, warning, err := newGHCLIClient(execOption).NewSnapshot("", "").FetchDiff()
		if err == nil || err.Error() != "bad credentials" {
			t.Fatalf("FetchDiff() error = %v, expected bad credentials", err)
		}
		if warning != "" {
			t.Fatalf("FetchDiff() warning = %q, expected empty on error", warning)
		}
	})

	t.Run("error with empty stderr falls back to exec error", func(t *testing.T) {
		t.Parallel()
		var calls [][]string
		execOption := recordingSnapshotExec(&calls, validPR, validRepo, "", "", errors.New("exit 1"))
		_, _, err := newGHCLIClient(execOption).NewSnapshot("", "").FetchDiff()
		if err == nil || err.Error() != "exit 1" {
			t.Fatalf("FetchDiff() error = %v, expected exit 1", err)
		}
	})

	t.Run("stderr warning preserved on success", func(t *testing.T) {
		t.Parallel()
		var calls [][]string
		execOption := recordingSnapshotExec(&calls, validPR, validRepo, "ok", "deprecation notice", nil)
		got, warning, err := newGHCLIClient(execOption).NewSnapshot("", "").FetchDiff()
		if err != nil {
			t.Fatalf("FetchDiff() unexpected error = %v", err)
		}
		if got != "ok" || warning != "deprecation notice" {
			t.Fatalf("FetchDiff() = %q warning %q, expected ok/deprecation notice", got, warning)
		}
	})

	t.Run("snapshot metadata error is returned", func(t *testing.T) {
		t.Parallel()
		execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			return buffers("", "", errors.New("boom"))
		})
		_, _, err := newGHCLIClient(execOption).NewSnapshot("", "").FetchDiff()
		if err == nil || err.Error() != "boom" {
			t.Fatalf("FetchDiff() error = %v, expected boom", err)
		}
	})
}

func TestSnapshotSharesPinnedRevisions(t *testing.T) {
	t.Parallel()
	var calls [][]string
	prJSON := testPRMetaJSON("fork/repo")
	repoJSON := testRepoMetaJSON("owner/repo", "https://github.example.com/owner/repo")
	execOption := recordingSnapshotExec(&calls, prJSON, repoJSON, "diff --git a/foo.go b/foo.go\n", "", nil)
	rest := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
		if method != http.MethodGet {
			t.Errorf("REST method = %q, expected %q", method, http.MethodGet)
		}
		if strings.HasSuffix(path, "/foo.go?ref="+testHeadSHA) {
			response, _ := newRESTResponse([]byte("file contents"))
			return response, nil
		}
		return nil, restHTTPError(http.StatusNotFound, "Not Found")
	}}
	var gotHosts []string
	restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
		gotHosts = append(gotHosts, host)
		return rest, nil
	})

	client := newGHCLIClient(execOption, restOption)
	snapshot := client.NewSnapshot("github.example.com/owner/repo", "42")
	cfg, err := config.LoadRemote(snapshot, config.RemoteOptions{UseHeadConfig: true})
	if err != nil {
		t.Fatalf("LoadRemote() unexpected error = %v", err)
	}
	if cfg.Found {
		t.Fatal("LoadRemote() Found = true, expected false")
	}
	diffOutput, _, err := snapshot.FetchDiff()
	if err != nil {
		t.Fatalf("FetchDiff() unexpected error = %v", err)
	}
	if diffOutput == "" {
		t.Fatal("FetchDiff() returned empty diff")
	}
	files, err := snapshot.FetchFilesAtPRHead([]string{"foo.go"})
	if err != nil {
		t.Fatalf("FetchFilesAtPRHead() unexpected error = %v", err)
	}
	if string(files["foo.go"]) != "file contents" {
		t.Fatalf("foo.go contents = %q", files["foo.go"])
	}

	if got := countExecCalls(calls, "pr"); got != 1 {
		t.Fatalf("pr metadata call count = %d, expected 1; calls=%v", got, calls)
	}
	if got := countExecCalls(calls, "repo"); got != 1 {
		t.Fatalf("repo metadata call count = %d, expected 1; calls=%v", got, calls)
	}
	wantAPI := []string{"api", "--hostname", "github.example.com", "-H", "Accept: application/vnd.github.diff", "repos/owner/repo/compare/" + testBaseSHA + "..." + testHeadSHA}
	if !reflect.DeepEqual(calls[len(calls)-1], wantAPI) {
		t.Fatalf("compare call = %v, expected %v", calls[len(calls)-1], wantAPI)
	}

	requests := rest.requestsSnapshot()
	wantRequests := []fakeRESTRequest{
		{method: http.MethodGet, path: "repos/fork/repo/contents/.github/gh-pr-todo.yml?ref=" + testHeadSHA},
		{method: http.MethodGet, path: "repos/fork/repo/contents/.gh-pr-todo.yml?ref=" + testHeadSHA},
		{method: http.MethodGet, path: "repos/owner/repo/contents/.github/gh-pr-todo.yml?ref=" + testBaseSHA},
		{method: http.MethodGet, path: "repos/owner/repo/contents/.gh-pr-todo.yml?ref=" + testBaseSHA},
		{method: http.MethodGet, path: "repos/fork/repo/contents/foo.go?ref=" + testHeadSHA},
	}
	if !reflect.DeepEqual(requests, wantRequests) {
		t.Fatalf("REST requests = %v, expected %v", requests, wantRequests)
	}
	if !reflect.DeepEqual(gotHosts, []string{"github.example.com"}) {
		t.Fatalf("REST factory hosts = %v, expected [github.example.com]", gotHosts)
	}
}

func TestFetchFileAtRef(t *testing.T) {
	t.Parallel()
	t.Run("fetches raw content with escaped path and ref", func(t *testing.T) {
		var gotHost string
		var gotBody *trackingBody
		client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
			if method != http.MethodGet {
				t.Errorf("REST method = %q, expected %q", method, http.MethodGet)
			}
			if path != "repos/owner/repo/contents/.github/gh%20pr-todo.yml?ref=feature%2Fconfig" {
				t.Errorf("REST path = %q", path)
			}
			response, body := newRESTResponse([]byte{0x00, 0xff, 0x01, 0x7f})
			gotBody = body
			return response, nil
		}}
		restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
			gotHost = host
			return client, nil
		})

		got, found, err := NewClient(restOption).FetchFileAtRef("owner/repo", ".github/gh pr-todo.yml", "feature/config")
		if err != nil {
			t.Fatalf("FetchFileAtRef() unexpected error: %v", err)
		}
		if !found {
			t.Fatal("FetchFileAtRef() found = false, expected true")
		}
		if !bytes.Equal(got, []byte{0x00, 0xff, 0x01, 0x7f}) {
			t.Fatalf("FetchFileAtRef() data = %v", got)
		}
		if gotHost != "" {
			t.Fatalf("REST host = %q, expected default host", gotHost)
		}
		if gotBody == nil || !gotBody.closed.Load() {
			t.Fatal("REST response body was not closed")
		}
	})

	t.Run("host-qualified repo uses the configured REST host", func(t *testing.T) {
		var gotHost string
		client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
			if path != "repos/owner/repo/contents/.gh-pr-todo.yml?ref=main" {
				t.Errorf("REST path = %q", path)
			}
			response, _ := newRESTResponse([]byte("severity: {}\n"))
			return response, nil
		}}
		restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
			gotHost = host
			return client, nil
		})

		_, found, err := NewClient(restOption).FetchFileAtRef("github.example.com/owner/repo", ".gh-pr-todo.yml", "main")
		if err != nil {
			t.Fatalf("FetchFileAtRef() unexpected error: %v", err)
		}
		if !found {
			t.Fatal("FetchFileAtRef() found = false, expected true")
		}
		if gotHost != "github.example.com" {
			t.Fatalf("REST host = %q, expected github.example.com", gotHost)
		}
	})

	t.Run("not found returns found false without error", func(t *testing.T) {
		client := &fakeRESTClient{handler: func(string, string) (*http.Response, error) {
			return nil, restHTTPError(http.StatusNotFound, "Not Found")
		}}
		restOption := WithRESTClientFactory(func(string) (RESTClient, error) {
			return client, nil
		})

		got, found, err := NewClient(restOption).FetchFileAtRef("owner/repo", ".gh-pr-todo.yml", "main")
		if err != nil {
			t.Fatalf("FetchFileAtRef() unexpected error: %v", err)
		}
		if found {
			t.Fatal("FetchFileAtRef() found = true, expected false")
		}
		if got != nil {
			t.Fatalf("FetchFileAtRef() data = %q, expected nil", got)
		}
	})

	t.Run("non-404 error includes file context", func(t *testing.T) {
		client := &fakeRESTClient{handler: func(string, string) (*http.Response, error) {
			return nil, restHTTPError(http.StatusInternalServerError, "server error")
		}}
		restOption := WithRESTClientFactory(func(string) (RESTClient, error) {
			return client, nil
		})

		_, found, err := NewClient(restOption).FetchFileAtRef("owner/repo", ".gh-pr-todo.yml", "feature/config")
		if found {
			t.Fatal("FetchFileAtRef() found = true, expected false")
		}
		if err == nil {
			t.Fatal("FetchFileAtRef() error = nil, expected error")
		}
		for _, want := range []string{"fetching .gh-pr-todo.yml from owner/repo at feature/config", "HTTP 500"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("FetchFileAtRef() error = %q, expected to contain %q", err, want)
			}
		}
	})

	t.Run("client construction error includes file context", func(t *testing.T) {
		restOption := WithRESTClientFactory(func(string) (RESTClient, error) {
			return nil, errors.New("factory boom")
		})
		_, _, err := NewClient(restOption).FetchFileAtRef("owner/repo", ".gh-pr-todo.yml", "main")
		if err == nil || !strings.Contains(err.Error(), "factory boom") {
			t.Fatalf("FetchFileAtRef() error = %v, expected factory boom", err)
		}
	})
}

func TestClientReusesOneRESTClientPerHost(t *testing.T) {
	t.Parallel()

	prJSON := testPRMetaJSON("owner/repo")
	repoJSON := testRepoMetaJSON("owner/repo", "https://github.com/owner/repo")
	execOption := staticSnapshotExec(prJSON, repoJSON)
	rest := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
		if method != http.MethodGet {
			t.Errorf("REST method = %q, expected %q", method, http.MethodGet)
		}
		response, _ := newRESTResponse([]byte("contents"))
		return response, nil
	}}
	factoryCalls := 0
	restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
		factoryCalls++
		return rest, nil
	})
	client := newGHCLIClient(execOption, restOption)
	snapshot := client.NewSnapshot("owner/repo", "42")

	for i := 0; i < 2; i++ {
		if _, found, err := client.FetchFileAtRef("owner/repo", ".gh-pr-todo.yml", "main"); err != nil || !found {
			t.Fatalf("FetchFileAtRef() = found %v, err %v; expected found without error", found, err)
		}
	}
	if _, err := snapshot.FetchFilesAtPRHead([]string{"foo.go"}); err != nil {
		t.Fatalf("FetchFilesAtPRHead() unexpected error: %v", err)
	}
	if factoryCalls != 1 {
		t.Fatalf("REST client factory count = %d, expected 1", factoryCalls)
	}
	if requests := rest.requestsSnapshot(); len(requests) != 3 {
		t.Fatalf("REST request count = %d, expected 3: %v", len(requests), requests)
	}
}

func TestSnapshotFetchFilesAtPRHeadEmptyPathsSkipsLookup(t *testing.T) {
	t.Parallel()

	execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
		t.Fatalf("unexpected gh exec call for empty paths: %v", args)
		return bytes.Buffer{}, bytes.Buffer{}, nil
	})
	restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
		t.Fatalf("unexpected REST client construction for empty paths: %q", host)
		return nil, nil
	})
	got, err := newGHCLIClient(execOption, restOption).NewSnapshot("o/r", "1").FetchFilesAtPRHead(nil)
	if err != nil {
		t.Fatalf("FetchFilesAtPRHead() unexpected error = %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("FetchFilesAtPRHead() = %v, expected empty non-nil map", got)
	}
}

func TestSnapshotFetchFilesAtPRHead(t *testing.T) {
	t.Parallel()
	prJSON := testPRMetaJSON("o/r")
	repoJSON := testRepoMetaJSON("o/r", "https://github.com/o/r")

	t.Run("returns pr view exec error", func(t *testing.T) {
		execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			return bytes.Buffer{}, bytes.Buffer{}, errors.New("boom")
		})
		c := newGHCLIClient(execOption)
		got, err := c.NewSnapshot("", "").FetchFilesAtPRHead([]string{"foo.go"})
		if err == nil || err.Error() != "boom" {
			t.Fatalf("expected boom error, got %v", err)
		}
		if got != nil {
			t.Fatalf("expected nil files, got %v", got)
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			return *bytes.NewBufferString("not-json"), bytes.Buffer{}, nil
		})
		c := newGHCLIClient(execOption)
		_, err := c.NewSnapshot("", "").FetchFilesAtPRHead([]string{"foo.go"})
		if err == nil {
			t.Fatal("expected json error, got nil")
		}
	})

	t.Run("empty meta", func(t *testing.T) {
		execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			if args[0] == "pr" {
				return *bytes.NewBufferString(`{}`), bytes.Buffer{}, nil
			}
			return *bytes.NewBufferString(repoJSON), bytes.Buffer{}, nil
		})
		c := newGHCLIClient(execOption)
		_, err := c.NewSnapshot("", "").FetchFilesAtPRHead([]string{"foo.go"})
		if err == nil || err.Error() != "could not determine PR head" {
			t.Fatalf("expected PR head error, got %v", err)
		}
	})

	t.Run("rest client construction error", func(t *testing.T) {
		execOption := staticSnapshotExec(prJSON, repoJSON)
		restOption := WithRESTClientFactory(func(string) (RESTClient, error) {
			return nil, errors.New("factory boom")
		})
		files, err := newGHCLIClient(execOption, restOption).NewSnapshot("o/r", "1").FetchFilesAtPRHead([]string{"foo.go"})
		if err == nil || !strings.Contains(err.Error(), "factory boom") {
			t.Fatalf("expected factory boom, got %v", err)
		}
		if len(files) != 0 {
			t.Fatalf("expected no files, got %v", files)
		}
	})

	t.Run("success with repo and pr", func(t *testing.T) {
		var calls [][]string
		execOption := recordingSnapshotExec(&calls, prJSON, repoJSON, "", "", nil)
		var gotHost string
		client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
			if method != http.MethodGet {
				t.Errorf("REST method = %q, expected %q", method, http.MethodGet)
			}
			if path != "repos/o/r/contents/foo.go?ref="+testHeadSHA {
				t.Errorf("REST path = %q", path)
			}
			response, _ := newRESTResponse([]byte("file contents"))
			return response, nil
		}}
		restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
			gotHost = host
			return client, nil
		})
		c := newGHCLIClient(execOption, restOption)
		got, err := c.NewSnapshot("o/r", "1").FetchFilesAtPRHead([]string{"foo.go"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if string(got["foo.go"]) != "file contents" {
			t.Fatalf("got %v", got)
		}
		wantCalls := [][]string{
			{"pr", "view", "--json", "baseRefName,baseRefOid,headRefOid,headRepository,headRepositoryOwner", "-R", "o/r", "1"},
			{"repo", "view", "o/r", "--json", "defaultBranchRef,nameWithOwner,url"},
		}
		if !reflect.DeepEqual(sortedCalls(calls), wantCalls) {
			t.Fatalf("ghExec calls = %v, expected %v", calls, wantCalls)
		}
		requests := client.requestsSnapshot()
		wantRequests := []fakeRESTRequest{{method: http.MethodGet, path: "repos/o/r/contents/foo.go?ref=" + testHeadSHA}}
		if !reflect.DeepEqual(requests, wantRequests) {
			t.Fatalf("REST requests = %v, expected %v", requests, wantRequests)
		}
		if gotHost != "" {
			t.Fatalf("REST host = %q, expected default host", gotHost)
		}
	})

	t.Run("fetches changed files with bounded concurrency", func(t *testing.T) {
		paths := make([]string, 0, 16)
		for i := range 16 {
			paths = append(paths, fmt.Sprintf("file%d.go", i))
		}

		var active, maxActive atomic.Int32
		execOption := staticSnapshotExec(prJSON, repoJSON)
		client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
			if method != http.MethodGet {
				t.Errorf("REST method = %q, expected %q", method, http.MethodGet)
			}
			current := active.Add(1)
			defer active.Add(-1)
			for {
				maximum := maxActive.Load()
				if current <= maximum || maxActive.CompareAndSwap(maximum, current) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			response, _ := newRESTResponse([]byte("file contents"))
			return response, nil
		}}
		restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
			if host != "" {
				t.Errorf("REST host = %q, expected default host", host)
			}
			return client, nil
		})

		got, err := newGHCLIClient(execOption, restOption).NewSnapshot("o/r", "1").FetchFilesAtPRHead(paths)
		if err != nil {
			t.Fatalf("FetchFilesAtPRHead() unexpected error: %v", err)
		}
		if len(got) != 16 {
			t.Fatalf("FetchFilesAtPRHead() returned %d files, expected 16", len(got))
		}
		if maxActive.Load() != maxConcurrentFileFetches {
			t.Fatalf("maximum concurrent file fetches = %d, expected %d", maxActive.Load(), maxConcurrentFileFetches)
		}
	})

	t.Run("escapes changed file path and uses enterprise host", func(t *testing.T) {
		execOption := staticSnapshotExec(prJSON, testRepoMetaJSON("o/r", "https://github.example.com/o/r"))
		client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
			want := "repos/o/r/contents/.github/gh%20pr-todo.yml?ref=" + testHeadSHA
			if path != want {
				t.Errorf("REST path = %q, expected %q", path, want)
			}
			response, _ := newRESTResponse([]byte("file contents"))
			return response, nil
		}}
		var gotHost string
		restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
			gotHost = host
			return client, nil
		})

		got, err := newGHCLIClient(execOption, restOption).NewSnapshot("github.example.com/o/r", "1").FetchFilesAtPRHead([]string{".github/gh pr-todo.yml"})
		if err != nil {
			t.Fatalf("FetchFilesAtPRHead() unexpected error: %v", err)
		}
		if string(got[".github/gh pr-todo.yml"]) != "file contents" {
			t.Fatalf("got %v", got)
		}
		if gotHost != "github.example.com" {
			t.Fatalf("REST host = %q, expected github.example.com", gotHost)
		}
	})

	t.Run("partial failure returns error and partial files", func(t *testing.T) {
		execOption := staticSnapshotExec(prJSON, repoJSON)
		client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
			if strings.Contains(path, "/foo.go?") {
				response, _ := newRESTResponse([]byte("foo contents"))
				return response, nil
			}
			return nil, restHTTPError(http.StatusNotFound, "Not Found")
		}}
		restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
			if host != "" {
				t.Errorf("REST host = %q, expected default host", host)
			}
			return client, nil
		})
		c := newGHCLIClient(execOption, restOption)
		got, err := c.NewSnapshot("", "").FetchFilesAtPRHead([]string{"foo.go", "bar.go"})
		if err == nil || !strings.Contains(err.Error(), "failed to fetch 1") {
			t.Fatalf("expected failed-to-fetch error, got %v", err)
		}
		if !strings.Contains(err.Error(), "bar.go") {
			t.Fatalf("expected error to include failed path bar.go, got %q", err.Error())
		}
		var httpErr *api.HTTPError
		if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusNotFound {
			t.Fatalf("expected error to wrap HTTP 404 cause, got %v", err)
		}
		if string(got["foo.go"]) != "foo contents" {
			t.Fatalf("expected foo.go to be present with successful contents, got map=%v", got)
		}
		if _, ok := got["bar.go"]; ok {
			t.Fatalf("expected bar.go to be absent (fetch failed), got map=%v", got)
		}
	})

	t.Run("multiple failures include each path and cause in diff order", func(t *testing.T) {
		execOption := staticSnapshotExec(prJSON, repoJSON)
		client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
			if strings.Contains(path, "/foo.go?") {
				return nil, restHTTPError(http.StatusUnauthorized, "bad credentials")
			}
			return nil, restHTTPError(http.StatusNotFound, "Not Found")
		}}
		restOption := WithRESTClientFactory(func(string) (RESTClient, error) {
			return client, nil
		})

		got, err := newGHCLIClient(execOption, restOption).NewSnapshot("", "").FetchFilesAtPRHead([]string{"foo.go", "bar.go"})
		if err == nil {
			t.Fatal("expected failed-to-fetch error, got nil")
		}
		gotErr := err.Error()
		for _, want := range []string{"failed to fetch 2", "foo.go", "bar.go", "bad credentials", "Not Found"} {
			if !strings.Contains(gotErr, want) {
				t.Fatalf("error = %q, expected to contain %q", gotErr, want)
			}
		}
		if strings.Index(gotErr, "foo.go") > strings.Index(gotErr, "bar.go") {
			t.Fatalf("error = %q, expected foo.go before bar.go", gotErr)
		}
		if len(got) != 0 {
			t.Fatalf("expected no successful file contents, got map=%v", got)
		}
	})
}

func TestSnapshotFetchFilesAtPRHeadOlderGH(t *testing.T) {
	t.Parallel()
	prJSON := fmt.Sprintf(`{"baseRefName":"main","baseRefOid":%q,"headRefOid":%q,"headRepository":{"id":"R_123","name":"repo"},"headRepositoryOwner":{"login":"fork"}}`, testBaseSHA, testHeadSHA)
	repoJSON := testRepoMetaJSON("owner/repo", "https://github.com/owner/repo")
	execOption := staticSnapshotExec(prJSON, repoJSON)
	client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
		response, _ := newRESTResponse([]byte("file contents"))
		return response, nil
	}}
	restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
		return client, nil
	})

	got, err := newGHCLIClient(execOption, restOption).NewSnapshot("owner/repo", "42").FetchFilesAtPRHead([]string{"foo.go"})
	if err != nil {
		t.Fatalf("FetchFilesAtPRHead() unexpected error: %v", err)
	}
	if string(got["foo.go"]) != "file contents" {
		t.Fatalf("foo.go content = %q, want file contents", got["foo.go"])
	}
	wantRequests := []fakeRESTRequest{{method: http.MethodGet, path: "repos/fork/repo/contents/foo.go?ref=" + testHeadSHA}}
	if requests := client.requestsSnapshot(); !reflect.DeepEqual(requests, wantRequests) {
		t.Fatalf("REST requests = %v, expected %v", requests, wantRequests)
	}
}

func TestDefaultAPIClients(t *testing.T) {
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_HOST", "")
	t.Setenv("GH_TOKEN", "test-token")
	t.Setenv("GH_ENTERPRISE_TOKEN", "test-enterprise-token")

	client := NewClient()
	for _, host := range []string{"", "ghe.example.com"} {
		t.Run(fmt.Sprintf("host %q", host), func(t *testing.T) {
			rest, err := client.restClientFactory(host)
			if err != nil || rest == nil {
				t.Fatalf("REST client for %q = %v, %v; expected client", host, rest, err)
			}
			diff, err := client.diffClientFactory(host)
			if err != nil || diff == nil {
				t.Fatalf("diff client for %q = %v, %v; expected client", host, diff, err)
			}
			graphQL, err := client.graphQLClientFactory(host)
			if err != nil || graphQL == nil {
				t.Fatalf("GraphQL client for %q = %v, %v; expected client", host, graphQL, err)
			}
		})
	}
}

func TestRESTClientForHostInitializesZeroValueCache(t *testing.T) {
	t.Parallel()
	calls := 0
	client := &Client{restClientFactory: func(string) (RESTClient, error) {
		calls++
		return &fakeRESTClient{}, nil
	}}

	first, err := client.restClientForHost("")
	if err != nil {
		t.Fatalf("restClientForHost() unexpected error: %v", err)
	}
	second, err := client.restClientForHost("")
	if err != nil {
		t.Fatalf("restClientForHost() unexpected error: %v", err)
	}
	if first != second || calls != 1 {
		t.Fatalf("restClientForHost() built %d clients, expected one cached client", calls)
	}
}

type closeErrorBody struct {
	*bytes.Reader
}

func (closeErrorBody) Close() error { return errors.New("close boom") }

func TestFetchFileAtRefResponseErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		response *http.Response
		wantErr  string
	}{
		{name: "nil response", response: nil, wantErr: "REST client returned an empty response"},
		{name: "nil body", response: &http.Response{StatusCode: http.StatusOK}, wantErr: "REST client returned an empty response"},
		{
			name:     "body close failure",
			response: &http.Response{StatusCode: http.StatusOK, Body: closeErrorBody{Reader: bytes.NewReader([]byte("data"))}},
			wantErr:  "closing REST response body: close boom",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := &fakeRESTClient{handler: func(string, string) (*http.Response, error) {
				return tt.response, nil
			}}
			restOption := WithRESTClientFactory(func(string) (RESTClient, error) {
				return client, nil
			})

			_, found, err := NewClient(restOption).FetchFileAtRef("owner/repo", ".gh-pr-todo.yml", "main")
			if found {
				t.Fatal("FetchFileAtRef() found = true, expected false")
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("FetchFileAtRef() error = %v, expected to contain %q", err, tt.wantErr)
			}
		})
	}
}
