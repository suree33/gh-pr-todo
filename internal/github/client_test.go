package github

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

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

func TestFetchDiff(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		repo        string
		pr          string
		stdout      string
		stderr      string
		execErr     error
		wantOut     string
		wantErr     string
		wantWarning string
		wantArgs    []string
	}{
		{
			name:     "success without repo or pr",
			stdout:   "diff --git a/x b/x\n",
			wantOut:  "diff --git a/x b/x\n",
			wantArgs: []string{"pr", "diff"},
		},
		{
			name:     "success with repo and pr",
			repo:     "owner/repo",
			pr:       "42",
			stdout:   "diff body",
			wantOut:  "diff body",
			wantArgs: []string{"pr", "diff", "-R", "owner/repo", "42"},
		},
		{
			name:    "error with stderr message",
			stderr:  "  bad credentials  ",
			execErr: errors.New("exit 1"),
			wantErr: "bad credentials",
		},
		{
			name:    "error with empty stderr falls back to err",
			execErr: errors.New("exit 1"),
			wantErr: "exit 1",
		},
		{
			name:        "stderr warning printed on success",
			stdout:      "ok",
			stderr:      "deprecation notice",
			wantOut:     "ok",
			wantWarning: "deprecation notice",
			wantArgs:    []string{"pr", "diff"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotArgs []string
			execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
				gotArgs = args
				return *bytes.NewBufferString(tt.stdout), *bytes.NewBufferString(tt.stderr), tt.execErr
			})

			c := NewClient(execOption)
			got, gotWarning, gotErr := c.FetchDiff(tt.repo, tt.pr)

			if tt.wantErr != "" {
				if gotErr == nil {
					t.Fatalf("FetchDiff() error = nil, expected %q", tt.wantErr)
				}
				if gotErr.Error() != tt.wantErr {
					t.Fatalf("FetchDiff() error = %q, expected %q", gotErr.Error(), tt.wantErr)
				}
				if gotWarning != "" {
					t.Fatalf("warning = %q, expected empty on error path", gotWarning)
				}
				return
			}
			if gotErr != nil {
				t.Fatalf("FetchDiff() unexpected error = %v", gotErr)
			}
			if got != tt.wantOut {
				t.Fatalf("FetchDiff() = %q, expected %q", got, tt.wantOut)
			}
			if tt.wantArgs != nil && !reflect.DeepEqual(gotArgs, tt.wantArgs) {
				t.Fatalf("ghExec args = %v, expected %v", gotArgs, tt.wantArgs)
			}
			if gotWarning != tt.wantWarning {
				t.Fatalf("warning = %q, expected %q", gotWarning, tt.wantWarning)
			}
		})
	}
}

func TestFetchRemoteConfigRefs(t *testing.T) {
	t.Parallel()
	var calls [][]string
	execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
		copied := append([]string(nil), args...)
		calls = append(calls, copied)
		switch len(calls) {
		case 1:
			return *bytes.NewBufferString(`{"defaultBranchRef":{"name":"main"},"nameWithOwner":"owner/repo"}`), bytes.Buffer{}, nil
		case 2:
			return *bytes.NewBufferString(`{"baseRefName":"release","headRefOid":"abc123","headRepository":{"nameWithOwner":"fork/repo"}}`), bytes.Buffer{}, nil
		default:
			return bytes.Buffer{}, bytes.Buffer{}, errors.New("unexpected call")
		}
	})

	refs, err := NewClient(execOption).FetchRemoteConfigRefs("github.example.com/owner/repo", "42")
	if err != nil {
		t.Fatalf("FetchRemoteConfigRefs() unexpected error: %v", err)
	}
	wantCalls := [][]string{
		{"repo", "view", "github.example.com/owner/repo", "--json", "defaultBranchRef,nameWithOwner"},
		{"pr", "view", "--json", "baseRefName,headRefOid,headRepository,headRepositoryOwner", "-R", "github.example.com/owner/repo", "42"},
	}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("ghExec calls = %v, expected %v", calls, wantCalls)
	}
	if refs.DefaultRepo != "github.example.com/owner/repo" || refs.BaseRepo != "github.example.com/owner/repo" || refs.HeadRepo != "github.example.com/fork/repo" {
		t.Fatalf("refs repos = default %q base %q head %q", refs.DefaultRepo, refs.BaseRepo, refs.HeadRepo)
	}
	if refs.DefaultBranchRef != "main" || refs.BaseBranchRef != "release" || refs.HeadRefOid != "abc123" {
		t.Fatalf("refs = %+v", refs)
	}
}

func TestFetchRemoteConfigRefsOlderGH(t *testing.T) {
	t.Parallel()
	execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
		switch args[0] {
		case "repo":
			return *bytes.NewBufferString(`{"defaultBranchRef":{"name":"main"},"nameWithOwner":"owner/repo"}`), bytes.Buffer{}, nil
		case "pr":
			return *bytes.NewBufferString(`{"baseRefName":"main","headRefOid":"abc123","headRepository":{"id":"R_123","name":"repo"},"headRepositoryOwner":{"login":"fork"}}`), bytes.Buffer{}, nil
		default:
			return bytes.Buffer{}, bytes.Buffer{}, errors.New("unexpected call")
		}
	})

	refs, err := NewClient(execOption).FetchRemoteConfigRefs("github.example.com/owner/repo", "42")
	if err != nil {
		t.Fatalf("FetchRemoteConfigRefs() unexpected error: %v", err)
	}
	if refs.HeadRepo != "github.example.com/fork/repo" || refs.HeadRefOid != "abc123" {
		t.Fatalf("head repo = %q, head ref = %q; want github.example.com/fork/repo at abc123", refs.HeadRepo, refs.HeadRefOid)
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
}

func TestClientReusesOneRESTClientPerHost(t *testing.T) {
	t.Parallel()

	execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
		return *bytes.NewBufferString(`{"headRefOid":"abc123","headRepository":{"nameWithOwner":"owner/repo"}}`), bytes.Buffer{}, nil
	})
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
	client := NewClient(execOption, restOption)

	for i := 0; i < 2; i++ {
		if _, found, err := client.FetchFileAtRef("owner/repo", ".gh-pr-todo.yml", "main"); err != nil || !found {
			t.Fatalf("FetchFileAtRef() = found %v, err %v; expected found without error", found, err)
		}
	}
	if _, err := client.FetchFilesAtPRHead("owner/repo", "42", []string{"foo.go"}); err != nil {
		t.Fatalf("FetchFilesAtPRHead() unexpected error: %v", err)
	}
	if factoryCalls != 1 {
		t.Fatalf("REST client factory count = %d, expected 1", factoryCalls)
	}
	if requests := rest.requestsSnapshot(); len(requests) != 3 {
		t.Fatalf("REST request count = %d, expected 3: %v", len(requests), requests)
	}
}

func TestFetchFilesAtPRHeadEmptyPathsSkipsLookup(t *testing.T) {
	t.Parallel()

	execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
		t.Fatalf("unexpected gh exec call for empty paths: %v", args)
		return bytes.Buffer{}, bytes.Buffer{}, nil
	})
	restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
		t.Fatalf("unexpected REST client construction for empty paths: %q", host)
		return nil, nil
	})
	got, err := NewClient(execOption, restOption).FetchFilesAtPRHead("o/r", "1", nil)
	if err != nil {
		t.Fatalf("FetchFilesAtPRHead() unexpected error = %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("FetchFilesAtPRHead() = %v, expected empty non-nil map", got)
	}
}

func TestFetchFilesAtPRHead(t *testing.T) {
	t.Parallel()
	metaJSON := `{"headRefOid":"abc123","headRepository":{"nameWithOwner":"o/r"}}`

	t.Run("returns pr view exec error", func(t *testing.T) {
		execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			return bytes.Buffer{}, bytes.Buffer{}, errors.New("boom")
		})
		c := NewClient(execOption)
		got, err := c.FetchFilesAtPRHead("", "", []string{"foo.go"})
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
		c := NewClient(execOption)
		_, err := c.FetchFilesAtPRHead("", "", []string{"foo.go"})
		if err == nil {
			t.Fatal("expected json error, got nil")
		}
	})

	t.Run("empty meta", func(t *testing.T) {
		execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			return *bytes.NewBufferString(`{}`), bytes.Buffer{}, nil
		})
		c := NewClient(execOption)
		_, err := c.FetchFilesAtPRHead("", "", []string{"foo.go"})
		if err == nil || err.Error() != "could not determine PR head" {
			t.Fatalf("expected PR head error, got %v", err)
		}
	})

	t.Run("success with repo and pr", func(t *testing.T) {
		var calls [][]string
		execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			calls = append(calls, args)
			return *bytes.NewBufferString(metaJSON), bytes.Buffer{}, nil
		})
		var gotHost string
		client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
			if method != http.MethodGet {
				t.Errorf("REST method = %q, expected %q", method, http.MethodGet)
			}
			if path != "repos/o/r/contents/foo.go?ref=abc123" {
				t.Errorf("REST path = %q", path)
			}
			response, _ := newRESTResponse([]byte("file contents"))
			return response, nil
		}}
		restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
			gotHost = host
			return client, nil
		})
		c := NewClient(execOption, restOption)
		got, err := c.FetchFilesAtPRHead("o/r", "1", []string{"foo.go"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if string(got["foo.go"]) != "file contents" {
			t.Fatalf("got %v", got)
		}
		if len(calls) != 1 {
			t.Fatalf("expected 1 ghExec call, got %d: %v", len(calls), calls)
		}
		expectedFirst := []string{"pr", "view", "--json", "headRefOid,headRepository,headRepositoryOwner", "-R", "o/r", "1"}
		if !reflect.DeepEqual(calls[0], expectedFirst) {
			t.Fatalf("first call args = %v, expected %v", calls[0], expectedFirst)
		}
		requests := client.requestsSnapshot()
		wantRequests := []fakeRESTRequest{{method: http.MethodGet, path: "repos/o/r/contents/foo.go?ref=abc123"}}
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
		execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			return *bytes.NewBufferString(metaJSON), bytes.Buffer{}, nil
		})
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

		got, err := NewClient(execOption, restOption).FetchFilesAtPRHead("o/r", "1", paths)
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

	t.Run("escapes changed file path and ref when fetching raw contents", func(t *testing.T) {
		metaJSON := `{"headRefOid":"feature/sha","headRepository":{"nameWithOwner":"o/r"}}`
		execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			return *bytes.NewBufferString(metaJSON), bytes.Buffer{}, nil
		})
		client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
			want := "repos/o/r/contents/.github/gh%20pr-todo.yml?ref=feature%2Fsha"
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

		got, err := NewClient(execOption, restOption).FetchFilesAtPRHead("github.example.com/o/r", "1", []string{".github/gh pr-todo.yml"})
		if err != nil {
			t.Fatalf("FetchFilesAtPRHead() unexpected error: %v", err)
		}
		if string(got[".github/gh pr-todo.yml"]) != "file contents" {
			t.Fatalf("got %v", got)
		}
		if gotHost != "github.example.com" {
			t.Fatalf("REST host = %q, expected github.example.com", gotHost)
		}
		requests := client.requestsSnapshot()
		want := []fakeRESTRequest{{method: http.MethodGet, path: "repos/o/r/contents/.github/gh%20pr-todo.yml?ref=feature%2Fsha"}}
		if !reflect.DeepEqual(requests, want) {
			t.Fatalf("REST requests = %v, expected %v", requests, want)
		}
	})

	t.Run("partial failure returns error and partial files", func(t *testing.T) {
		execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			return *bytes.NewBufferString(metaJSON), bytes.Buffer{}, nil
		})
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
		c := NewClient(execOption, restOption)
		got, err := c.FetchFilesAtPRHead("", "", []string{"foo.go", "bar.go"})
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
		execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			return *bytes.NewBufferString(metaJSON), bytes.Buffer{}, nil
		})
		client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
			if strings.Contains(path, "/foo.go?") {
				return nil, restHTTPError(http.StatusUnauthorized, "bad credentials")
			}
			return nil, restHTTPError(http.StatusNotFound, "Not Found")
		}}
		restOption := WithRESTClientFactory(func(string) (RESTClient, error) {
			return client, nil
		})

		got, err := NewClient(execOption, restOption).FetchFilesAtPRHead("", "", []string{"foo.go", "bar.go"})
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

func TestFetchFilesAtPRHeadOlderGH(t *testing.T) {
	t.Parallel()
	execOption := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
		return *bytes.NewBufferString(`{"headRefOid":"abc123","headRepository":{"id":"R_123","name":"repo"},"headRepositoryOwner":{"login":"fork"}}`), bytes.Buffer{}, nil
	})
	client := &fakeRESTClient{handler: func(method, path string) (*http.Response, error) {
		response, _ := newRESTResponse([]byte("file contents"))
		return response, nil
	}}
	restOption := WithRESTClientFactory(func(host string) (RESTClient, error) {
		return client, nil
	})

	got, err := NewClient(execOption, restOption).FetchFilesAtPRHead("owner/repo", "42", []string{"foo.go"})
	if err != nil {
		t.Fatalf("FetchFilesAtPRHead() unexpected error: %v", err)
	}
	if string(got["foo.go"]) != "file contents" {
		t.Fatalf("foo.go content = %q, want file contents", got["foo.go"])
	}
	wantRequests := []fakeRESTRequest{{method: http.MethodGet, path: "repos/fork/repo/contents/foo.go?ref=abc123"}}
	if requests := client.requestsSnapshot(); !reflect.DeepEqual(requests, wantRequests) {
		t.Fatalf("REST requests = %v, expected %v", requests, wantRequests)
	}
}
