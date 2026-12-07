package github

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Suree33/gh-pr-todo/internal/config"
	"github.com/Suree33/gh-pr-todo/internal/scan"
	"github.com/Suree33/gh-pr-todo/internal/todotype"
	"github.com/cli/go-gh/v2/pkg/api"
)

type fakeGraphQLRequest struct {
	query     string
	variables map[string]interface{}
}

// fakeGraphQLClient decodes a canned data payload into the response and then
// returns err, as go-gh does for responses that carry both data and errors.
type fakeGraphQLClient struct {
	mu       sync.Mutex
	requests []fakeGraphQLRequest
	handler  func(query string, variables map[string]interface{}) (data string, err error)
}

func (f *fakeGraphQLClient) Do(query string, variables map[string]interface{}, response interface{}) error {
	f.mu.Lock()
	f.requests = append(f.requests, fakeGraphQLRequest{query: query, variables: variables})
	f.mu.Unlock()
	data, err := f.handler(query, variables)
	if data != "" {
		if decodeErr := json.Unmarshal([]byte(data), response); decodeErr != nil {
			return decodeErr
		}
	}
	return err
}

func (f *fakeGraphQLClient) requestsSnapshot() []fakeGraphQLRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeGraphQLRequest(nil), f.requests...)
}

func graphQLOption(client GraphQLClient, hosts *[]string) Option {
	var mu sync.Mutex
	return WithGraphQLClientFactory(func(host string) (GraphQLClient, error) {
		mu.Lock()
		defer mu.Unlock()
		if hosts != nil {
			*hosts = append(*hosts, host)
		}
		return client, nil
	})
}

func diffOption(client RESTClient) Option {
	return WithDiffClientFactory(func(string) (RESTClient, error) { return client, nil })
}

// forbidExec fails the test if the gh CLI is invoked.
func forbidExec(t *testing.T) Option {
	return WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
		t.Errorf("unexpected gh call %v", args)
		return buffers("", "", errors.New("unexpected gh call"))
	})
}

func testMetadataData(nameWithOwner, rawURL, headOwner string) string {
	return fmt.Sprintf(`{"repository":{"nameWithOwner":%q,"url":%q,"defaultBranchRef":{"name":"main"},`+
		`"pullRequest":{"baseRefName":"main","baseRefOid":%q,"headRefOid":%q,"headRepository":{"name":"repo"},"headRepositoryOwner":{"login":%q}}}}`,
		nameWithOwner, rawURL, testBaseSHA, testHeadSHA, headOwner)
}

func TestGraphQLTarget(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                string
		repo, pr            string
		wantHost, wantOwner string
		wantName            string
		wantNumber          int
		wantOK              bool
	}{
		{name: "owner/repo and number", repo: "owner/repo", pr: "42", wantOwner: "owner", wantName: "repo", wantNumber: 42, wantOK: true},
		{name: "enterprise host", repo: "ghe.example.com/owner/my.repo", pr: "7", wantHost: "ghe.example.com", wantOwner: "owner", wantName: "my.repo", wantNumber: 7, wantOK: true},
		{name: "largest accepted number", repo: "o/r", pr: "999999999", wantOwner: "o", wantName: "r", wantNumber: 999999999, wantOK: true},
		{name: "current branch needs gh", repo: "", pr: ""},
		{name: "local number needs gh", repo: "", pr: "42"},
		{name: "branch name needs gh", repo: "o/r", pr: "feature"},
		{name: "hash prefix needs gh", repo: "o/r", pr: "#42"},
		{name: "signed number needs gh", repo: "o/r", pr: "+42"},
		{name: "leading zero needs gh", repo: "o/r", pr: "042"},
		{name: "zero needs gh", repo: "o/r", pr: "0"},
		{name: "number beyond GraphQL Int needs gh", repo: "o/r", pr: "1234567890"},
		{name: "URL argument needs gh", repo: "o/r", pr: "https://github.com/o/r/pull/1"},
		{name: "host gh would normalize needs gh", repo: "GHE.example.com/o/r", pr: "1"},
		{name: "empty host needs gh", repo: "/o/r", pr: "1"},
		{name: "too many segments needs gh", repo: "a/b/c/d", pr: "1"},
		{name: "ssh remote needs gh", repo: "git@github.com:o/r", pr: "1"},
		{name: "empty owner needs gh", repo: "/r", pr: "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host, owner, name, number, ok := graphQLTarget(tt.repo, tt.pr)
			if host != tt.wantHost || owner != tt.wantOwner || name != tt.wantName || number != tt.wantNumber || ok != tt.wantOK {
				t.Fatalf("graphQLTarget(%q, %q) = %q, %q, %q, %d, %v; want %q, %q, %q, %d, %v",
					tt.repo, tt.pr, host, owner, name, number, ok, tt.wantHost, tt.wantOwner, tt.wantName, tt.wantNumber, tt.wantOK)
			}
		})
	}
}

func TestSnapshotRefsFromOneGraphQLRequest(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		repo   string
		data   string
		host   string
		ghPR   string
		ghRepo string
		vars   map[string]interface{}
	}{
		{
			name:   "fork PR on GitHub.com",
			repo:   "owner/repo",
			data:   testMetadataData("owner/repo", "https://github.com/owner/repo", "fork"),
			ghPR:   fmt.Sprintf(`{"baseRefName":"main","baseRefOid":%q,"headRefOid":%q,"headRepository":{"id":"R_1","name":"repo"},"headRepositoryOwner":{"login":"fork"}}`, testBaseSHA, testHeadSHA),
			ghRepo: testRepoMetaJSON("owner/repo", "https://github.com/owner/repo"),
			vars:   map[string]interface{}{"owner": "owner", "name": "repo", "number": 42},
		},
		{
			name:   "enterprise host",
			repo:   "github.example.com/owner/repo",
			host:   "github.example.com",
			data:   testMetadataData("owner/repo", "https://github.example.com/owner/repo", "owner"),
			ghPR:   fmt.Sprintf(`{"baseRefName":"main","baseRefOid":%q,"headRefOid":%q,"headRepository":{"id":"R_1","name":"repo"},"headRepositoryOwner":{"login":"owner"}}`, testBaseSHA, testHeadSHA),
			ghRepo: testRepoMetaJSON("owner/repo", "https://github.example.com/owner/repo"),
			vars:   map[string]interface{}{"owner": "owner", "name": "repo", "number": 42},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			graphQL := &fakeGraphQLClient{handler: func(string, map[string]interface{}) (string, error) { return tt.data, nil }}
			var hosts []string
			snapshot := NewClient(forbidExec(t), graphQLOption(graphQL, &hosts)).NewSnapshot(tt.repo, "42")
			refs, err := snapshot.FetchRemoteConfigRefs()
			if err != nil {
				t.Fatalf("FetchRemoteConfigRefs() unexpected error: %v", err)
			}
			if _, err := snapshot.FetchRemoteConfigRefs(); err != nil {
				t.Fatalf("second FetchRemoteConfigRefs() unexpected error: %v", err)
			}

			requests := graphQL.requestsSnapshot()
			if len(requests) != 1 {
				t.Fatalf("GraphQL requests = %d, want 1", len(requests))
			}
			if requests[0].query != scanMetadataQuery || !reflect.DeepEqual(requests[0].variables, tt.vars) {
				t.Fatalf("GraphQL request = %+v, want metadata query with %v", requests[0], tt.vars)
			}
			if !reflect.DeepEqual(hosts, []string{tt.host}) {
				t.Fatalf("GraphQL hosts = %q, want [%q]", hosts, tt.host)
			}

			// The same metadata through `gh pr view` and `gh repo view` must
			// produce identical refs.
			want, err := newGHCLIClient(staticSnapshotExec(tt.ghPR, tt.ghRepo)).NewSnapshot(tt.repo, "42").FetchRemoteConfigRefs()
			if err != nil {
				t.Fatalf("gh CLI FetchRemoteConfigRefs() unexpected error: %v", err)
			}
			if !reflect.DeepEqual(refs, want) {
				t.Fatalf("GraphQL refs = %+v, gh CLI refs = %+v", refs, want)
			}
		})
	}
}

func TestSnapshotRefsFallBackToGH(t *testing.T) {
	t.Parallel()
	prJSON := testPRMetaJSON("owner/repo")
	repoJSON := testRepoMetaJSON("owner/repo", "https://github.com/owner/repo")
	wantCalls := [][]string{
		{"pr", "view", "--json", "baseRefName,baseRefOid,headRefOid,headRepository,headRepositoryOwner", "-R", "owner/repo", "42"},
		{"repo", "view", "owner/repo", "--json", "defaultBranchRef,nameWithOwner,url"},
	}
	for _, tt := range []struct {
		name    string
		factory GraphQLClientFactory
	}{
		{name: "client construction fails", factory: func(string) (GraphQLClient, error) { return nil, errors.New("no token") }},
		{name: "request fails", factory: func(string) (GraphQLClient, error) {
			return &fakeGraphQLClient{handler: func(string, map[string]interface{}) (string, error) {
				return "", &api.GraphQLError{Errors: []api.GraphQLErrorItem{{Type: "NOT_FOUND", Message: "Could not resolve to a PullRequest"}}}
			}}, nil
		}},
		{name: "repository is null", factory: func(string) (GraphQLClient, error) {
			return &fakeGraphQLClient{handler: func(string, map[string]interface{}) (string, error) { return `{"repository":null}`, nil }}, nil
		}},
		{name: "pull request is null", factory: func(string) (GraphQLClient, error) {
			return &fakeGraphQLClient{handler: func(string, map[string]interface{}) (string, error) {
				return `{"repository":{"nameWithOwner":"owner/repo","pullRequest":null}}`, nil
			}}, nil
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var calls [][]string
			client := NewClient(recordingSnapshotExec(&calls, prJSON, repoJSON, "", "", nil), WithGraphQLClientFactory(tt.factory))
			refs, err := client.NewSnapshot("owner/repo", "42").FetchRemoteConfigRefs()
			if err != nil {
				t.Fatalf("FetchRemoteConfigRefs() unexpected error: %v", err)
			}
			if refs.HeadRefOid != testHeadSHA || refs.BaseRefOid != testBaseSHA || refs.DefaultBranchRef != "main" {
				t.Fatalf("refs = %+v", refs)
			}
			if !reflect.DeepEqual(sortedCalls(calls), wantCalls) {
				t.Fatalf("gh calls = %v, want %v", calls, wantCalls)
			}
		})
	}

	t.Run("gh error is reported when both paths fail", func(t *testing.T) {
		t.Parallel()
		graphQL := &fakeGraphQLClient{handler: func(string, map[string]interface{}) (string, error) {
			return "", errors.New("GraphQL: Could not resolve to a PullRequest with the number of 99999.")
		}}
		exec := WithExec(func(args ...string) (bytes.Buffer, bytes.Buffer, error) {
			return buffers("", "", errors.New("gh execution failed: exit status 1"))
		})
		_, err := NewClient(exec, graphQLOption(graphQL, nil)).NewSnapshot("owner/repo", "99999").FetchRemoteConfigRefs()
		if err == nil || err.Error() != "gh execution failed: exit status 1" {
			t.Fatalf("FetchRemoteConfigRefs() error = %v, want the gh CLI error", err)
		}
	})

	t.Run("targets gh must resolve skip GraphQL", func(t *testing.T) {
		t.Parallel()
		factory := WithGraphQLClientFactory(func(host string) (GraphQLClient, error) {
			t.Errorf("unexpected GraphQL client for %q", host)
			return nil, errors.New("unexpected")
		})
		for _, target := range [][2]string{{"", ""}, {"", "42"}, {"owner/repo", "feature"}} {
			var calls [][]string
			client := NewClient(recordingSnapshotExec(&calls, prJSON, repoJSON, "", "", nil), factory)
			if _, err := client.NewSnapshot(target[0], target[1]).FetchRemoteConfigRefs(); err != nil {
				t.Fatalf("FetchRemoteConfigRefs(%q) unexpected error: %v", target, err)
			}
			if countExecCalls(calls, "pr") != 1 || countExecCalls(calls, "repo") != 1 {
				t.Fatalf("gh calls for %q = %v, want one pr view and one repo view", target, calls)
			}
		}
	})
}

func TestSnapshotFetchDiffInProcess(t *testing.T) {
	t.Parallel()
	metadata := &fakeGraphQLClient{handler: func(string, map[string]interface{}) (string, error) {
		return testMetadataData("owner/repo", "https://github.example.com/owner/repo", "fork"), nil
	}}

	t.Run("one compare request shared by prefetch and fetch", func(t *testing.T) {
		t.Parallel()
		diffClient := &fakeRESTClient{handler: func(string, string) (*http.Response, error) {
			response, _ := newRESTResponse([]byte("diff --git a/x b/x\n"))
			return response, nil
		}}
		var diffHosts []string
		var mu sync.Mutex
		diffFactory := WithDiffClientFactory(func(host string) (RESTClient, error) {
			mu.Lock()
			defer mu.Unlock()
			diffHosts = append(diffHosts, host)
			return diffClient, nil
		})
		snapshot := NewClient(forbidExec(t), graphQLOption(metadata, nil), diffFactory).NewSnapshot("github.example.com/owner/repo", "42")
		snapshot.PrefetchDiff()
		for i := 0; i < 2; i++ {
			got, warning, err := snapshot.FetchDiff()
			if err != nil || warning != "" || got != "diff --git a/x b/x\n" {
				t.Fatalf("FetchDiff() = %q, %q, %v", got, warning, err)
			}
		}
		wantRequests := []fakeRESTRequest{{method: http.MethodGet, path: "repos/owner/repo/compare/" + testBaseSHA + "..." + testHeadSHA}}
		if requests := diffClient.requestsSnapshot(); !reflect.DeepEqual(requests, wantRequests) {
			t.Fatalf("diff requests = %v, want %v", requests, wantRequests)
		}
		if !reflect.DeepEqual(diffHosts, []string{"github.example.com"}) {
			t.Fatalf("diff client hosts = %q, want [github.example.com]", diffHosts)
		}
	})

	wantAPI := []string{"api", "-H", "Accept: application/vnd.github.diff", "repos/owner/repo/compare/" + testBaseSHA + "..." + testHeadSHA}
	for _, tt := range []struct {
		name    string
		factory RESTClientFactory
	}{
		{name: "client construction fails", factory: func(string) (RESTClient, error) { return nil, errors.New("no token") }},
		{name: "request fails", factory: func(string) (RESTClient, error) {
			return &fakeRESTClient{handler: func(string, string) (*http.Response, error) {
				return nil, restHTTPError(http.StatusNotFound, "Not Found")
			}}, nil
		}},
		{name: "empty response", factory: func(string) (RESTClient, error) {
			return &fakeRESTClient{handler: func(string, string) (*http.Response, error) { return nil, nil }}, nil
		}},
	} {
		t.Run("falls back to gh api when "+tt.name, func(t *testing.T) {
			t.Parallel()
			var calls [][]string
			exec := recordingSnapshotExec(&calls, "", "", "", "gh: Not Found (HTTP 404)", errors.New("exit status 1"))
			graphQL := &fakeGraphQLClient{handler: func(string, map[string]interface{}) (string, error) {
				return testMetadataData("owner/repo", "https://github.com/owner/repo", "owner"), nil
			}}
			_, warning, err := NewClient(exec, graphQLOption(graphQL, nil), WithDiffClientFactory(tt.factory)).NewSnapshot("owner/repo", "42").FetchDiff()
			if err == nil || err.Error() != "gh: Not Found (HTTP 404)" || warning != "" {
				t.Fatalf("FetchDiff() warning %q error %v, want gh's error", warning, err)
			}
			if !reflect.DeepEqual(calls, [][]string{wantAPI}) {
				t.Fatalf("gh calls = %v, want only %v", calls, wantAPI)
			}
		})
	}
}

func blobEntry(mode int, text, oid string) string {
	return fmt.Sprintf(`{"mode":%d,"object":{"__typename":"Blob","oid":%q,"text":%q,"isBinary":false,"isTruncated":false}}`, mode, oid, text)
}

const (
	testConfigText = "severity:\n  warning:\n    - TODO\n"
	testConfigOID  = "4dd5cda9e678bd70270886e2dc310d45344b35b4"
)

func notFoundFile(path ...interface{}) api.GraphQLErrorItem {
	return api.GraphQLErrorItem{Type: "NOT_FOUND", Path: path, Message: "Could not resolve file"}
}

func TestLookupFilesAtRefsQuery(t *testing.T) {
	t.Parallel()
	graphQL := &fakeGraphQLClient{handler: func(string, map[string]interface{}) (string, error) { return `{}`, nil }}
	var hosts []string
	snapshot := NewClient(forbidExec(t), graphQLOption(graphQL, &hosts)).NewSnapshot("owner/repo", "42")
	files := []config.RemoteFile{
		{Repo: "fork/repo", Ref: testHeadSHA, Path: ".github/gh-pr-todo.yml"},
		{Repo: "fork/repo", Ref: testHeadSHA, Path: ".gh-pr-todo.yml"},
		{Repo: "owner/repo", Ref: "main", Path: ".github/gh-pr-todo.yml"},
	}
	snapshot.LookupFilesAtRefs(files)

	requests := graphQL.requestsSnapshot()
	if len(requests) != 1 {
		t.Fatalf("GraphQL requests = %d, want 1", len(requests))
	}
	wantQuery := `query($o0:String!,$n0:String!,$e0:String!,$p0_0:String!,$p0_1:String!,$o1:String!,$n1:String!,$e1:String!,$p1_0:String!){` +
		`r0:repository(owner:$o0,name:$n0){object(expression:$e0){__typename ... on Commit{` +
		`f0:file(path:$p0_0){` + configEntryFields + `}f1:file(path:$p0_1){` + configEntryFields + `}}}}` +
		`r1:repository(owner:$o1,name:$n1){object(expression:$e1){__typename ... on Commit{` +
		`f0:file(path:$p1_0){` + configEntryFields + `}}}}}`
	if requests[0].query != wantQuery {
		t.Fatalf("query =\n%s\nwant\n%s", requests[0].query, wantQuery)
	}
	wantVars := map[string]interface{}{
		"o0": "fork", "n0": "repo", "e0": testHeadSHA, "p0_0": ".github/gh-pr-todo.yml", "p0_1": ".gh-pr-todo.yml",
		"o1": "owner", "n1": "repo", "e1": "main", "p1_0": ".github/gh-pr-todo.yml",
	}
	if !reflect.DeepEqual(requests[0].variables, wantVars) {
		t.Fatalf("variables = %v, want %v", requests[0].variables, wantVars)
	}
	if !reflect.DeepEqual(hosts, []string{""}) {
		t.Fatalf("GraphQL hosts = %q, want default host", hosts)
	}
}

func TestLookupFilesAtRefsResults(t *testing.T) {
	t.Parallel()
	found := config.RemoteFileLookup{State: config.RemoteLookupFound, Data: []byte(testConfigText)}
	missing := config.RemoteFileLookup{State: config.RemoteLookupMissing}
	unknown := config.RemoteFileLookup{}
	twoFiles := []config.RemoteFile{
		{Repo: "owner/repo", Ref: "main", Path: ".github/gh-pr-todo.yml"},
		{Repo: "owner/repo", Ref: "main", Path: ".gh-pr-todo.yml"},
	}
	commit := func(f0, f1 string) string {
		return fmt.Sprintf(`{"r0":{"object":{"__typename":"Commit","f0":%s,"f1":%s}}}`, f0, f1)
	}
	missingBoth := &api.GraphQLError{Errors: []api.GraphQLErrorItem{notFoundFile("r0", "object", "f0"), notFoundFile("r0", "object", "f1")}}

	tests := []struct {
		name string
		data string
		err  error
		want []config.RemoteFileLookup
	}{
		{name: "missing paths reported as NOT_FOUND", data: commit("null", "null"), err: missingBoth, want: []config.RemoteFileLookup{missing, missing}},
		{name: "regular file whose text matches its blob id", data: commit(blobEntry(0o100644, testConfigText, testConfigOID), "null"),
			err:  &api.GraphQLError{Errors: []api.GraphQLErrorItem{notFoundFile("r0", "object", "f1")}},
			want: []config.RemoteFileLookup{found, missing}},
		{name: "executable file", data: commit("null", blobEntry(0o100755, testConfigText, testConfigOID)),
			err:  &api.GraphQLError{Errors: []api.GraphQLErrorItem{notFoundFile("r0", "object", "f0")}},
			want: []config.RemoteFileLookup{missing, found}},
		{name: "symlink is left to REST", data: commit(blobEntry(0o120000, ".gh-pr-todo.yml", "x"), blobEntry(0o100644, testConfigText, testConfigOID)), want: []config.RemoteFileLookup{unknown, found}},
		{name: "directory is left to REST", data: commit(`{"mode":16384,"object":{"__typename":"Tree"}}`, `{"mode":57344,"object":null}`), want: []config.RemoteFileLookup{unknown, unknown}},
		{name: "binary blob is left to REST", data: commit(`{"mode":33188,"object":{"__typename":"Blob","oid":"x","text":null,"isBinary":true}}`, `{"mode":33188,"object":{"__typename":"Blob","oid":"x","text":"t","isBinary":true}}`), want: []config.RemoteFileLookup{unknown, unknown}},
		{name: "truncated blob is left to REST", data: commit(`{"mode":33188,"object":{"__typename":"Blob","oid":"x","text":"t","isTruncated":true}}`, "null"), err: &api.GraphQLError{Errors: []api.GraphQLErrorItem{notFoundFile("r0", "object", "f1")}}, want: []config.RemoteFileLookup{unknown, missing}},
		{name: "re-encoded text is left to REST", data: commit(blobEntry(0o100644, testConfigText+"\ufffd", testConfigOID), blobEntry(0o100644, "", "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391")),
			want: []config.RemoteFileLookup{unknown, {State: config.RemoteLookupFound, Data: []byte{}}}},
		{name: "missing revision means missing files", data: `{"r0":{"object":null}}`, want: []config.RemoteFileLookup{missing, missing}},
		{name: "non-commit revision is left to REST", data: `{"r0":{"object":{"__typename":"Tag"}}}`, want: []config.RemoteFileLookup{unknown, unknown}},
		{name: "null repository is left to REST", data: `{"r0":null}`, want: []config.RemoteFileLookup{unknown, unknown}},
		{name: "absent file field is left to REST", data: `{"r0":{"object":{"__typename":"Commit","f0":null}}}`, err: &api.GraphQLError{Errors: []api.GraphQLErrorItem{notFoundFile("r0", "object", "f0")}}, want: []config.RemoteFileLookup{missing, unknown}},
		{name: "other GraphQL error type invalidates the batch", data: commit("null", "null"),
			err: &api.GraphQLError{Errors: []api.GraphQLErrorItem{notFoundFile("r0", "object", "f0"), {Type: "FORBIDDEN", Path: []interface{}{"r0", "object", "f1"}}}}, want: []config.RemoteFileLookup{unknown, unknown}},
		{name: "NOT_FOUND outside a file field invalidates the batch", data: `{"r0":null}`,
			err: &api.GraphQLError{Errors: []api.GraphQLErrorItem{notFoundFile("r0")}}, want: []config.RemoteFileLookup{unknown, unknown}},
		{name: "transport error invalidates the batch", err: errors.New("HTTP 502"), want: []config.RemoteFileLookup{unknown, unknown}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			graphQL := &fakeGraphQLClient{handler: func(string, map[string]interface{}) (string, error) { return tt.data, tt.err }}
			got := NewClient(forbidExec(t), graphQLOption(graphQL, nil)).lookupFilesAtRefs(twoFiles)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("lookupFilesAtRefs() = %+v, want %+v", got, tt.want)
			}
		})
	}

	t.Run("client construction error leaves every file unknown", func(t *testing.T) {
		t.Parallel()
		client := NewClient(WithGraphQLClientFactory(func(string) (GraphQLClient, error) { return nil, errors.New("no token") }))
		if got := client.lookupFilesAtRefs(twoFiles); !reflect.DeepEqual(got, []config.RemoteFileLookup{unknown, unknown}) {
			t.Fatalf("lookupFilesAtRefs() = %+v, want all unknown", got)
		}
	})

	t.Run("no files sends no request", func(t *testing.T) {
		t.Parallel()
		client := NewClient(WithGraphQLClientFactory(func(host string) (GraphQLClient, error) {
			t.Errorf("unexpected GraphQL client for %q", host)
			return nil, errors.New("unexpected")
		}))
		if got := client.lookupFilesAtRefs(nil); len(got) != 0 {
			t.Fatalf("lookupFilesAtRefs(nil) = %+v, want empty", got)
		}
	})

	t.Run("each host gets its own request", func(t *testing.T) {
		t.Parallel()
		graphQL := &fakeGraphQLClient{handler: func(string, map[string]interface{}) (string, error) {
			return `{"r0":{"object":null}}`, nil
		}}
		var hosts []string
		got := NewClient(graphQLOption(graphQL, &hosts)).lookupFilesAtRefs([]config.RemoteFile{
			{Repo: "ghe.example.com/owner/repo", Ref: "main", Path: ".gh-pr-todo.yml"},
			{Repo: "owner/repo", Ref: "main", Path: ".gh-pr-todo.yml"},
			{Repo: "ghe.example.com/owner/repo", Ref: "main", Path: ".github/gh-pr-todo.yml"},
		})
		if !reflect.DeepEqual(got, []config.RemoteFileLookup{missing, missing, missing}) {
			t.Fatalf("lookupFilesAtRefs() = %+v, want all missing", got)
		}
		if !reflect.DeepEqual(hosts, []string{"ghe.example.com", ""}) || len(graphQL.requestsSnapshot()) != 2 {
			t.Fatalf("GraphQL hosts = %q, requests = %d; want one request per host", hosts, len(graphQL.requestsSnapshot()))
		}
	})
}

// TestRemoteScanRequestCounts pins the request budget of one remote scan
// (#197): one GraphQL request for PR and repository metadata, one for every
// config candidate, one compare request for the diff, and only the file
// content requests syntax-aware detection needs. No gh subprocess runs.
func TestRemoteScanRequestCounts(t *testing.T) {
	t.Parallel()
	const diffText = "diff --git a/foo.go b/foo.go\n--- a/foo.go\n+++ b/foo.go\n@@ -1,1 +1,2 @@\n package foo\n+// TODO: add bar\n"
	for _, tt := range []struct {
		name          string
		useHeadConfig bool
		configData    string
		configErr     error
		wantFound     bool
	}{
		{
			name:       "no config anywhere",
			configData: `{"r0":{"object":{"__typename":"Commit","f0":null,"f1":null}}}`,
			configErr:  &api.GraphQLError{Errors: []api.GraphQLErrorItem{notFoundFile("r0", "object", "f0"), notFoundFile("r0", "object", "f1")}},
		},
		{
			name:          "fork head and base config with --use-head-config",
			useHeadConfig: true,
			configData:    `{"r0":{"object":{"__typename":"Commit","f0":null,"f1":null}},"r1":{"object":{"__typename":"Commit","f0":null,"f1":` + blobEntry(0o100644, testConfigText, testConfigOID) + `}}}`,
			configErr:     &api.GraphQLError{Errors: []api.GraphQLErrorItem{notFoundFile("r0", "object", "f0"), notFoundFile("r0", "object", "f1"), notFoundFile("r1", "object", "f0")}},
			wantFound:     true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var metadataRequests, configRequests atomic.Int32
			graphQL := &fakeGraphQLClient{handler: func(query string, _ map[string]interface{}) (string, error) {
				if query == scanMetadataQuery {
					metadataRequests.Add(1)
					return testMetadataData("owner/repo", "https://github.com/owner/repo", "fork"), nil
				}
				configRequests.Add(1)
				return tt.configData, tt.configErr
			}}
			diffClient := &fakeRESTClient{handler: func(string, string) (*http.Response, error) {
				response, _ := newRESTResponse([]byte(diffText))
				return response, nil
			}}
			contents := &fakeRESTClient{handler: func(string, string) (*http.Response, error) {
				response, _ := newRESTResponse([]byte("package foo\n// TODO: add bar\n"))
				return response, nil
			}}
			restOption := WithRESTClientFactory(func(string) (RESTClient, error) { return contents, nil })

			snapshot := NewClient(forbidExec(t), graphQLOption(graphQL, nil), diffOption(diffClient), restOption).NewSnapshot("owner/repo", "42")
			snapshot.PrefetchDiff()
			cfg, err := config.LoadRemote(snapshot, config.RemoteOptions{UseHeadConfig: tt.useHeadConfig})
			if err != nil {
				t.Fatalf("LoadRemote() unexpected error: %v", err)
			}
			if cfg.Found != tt.wantFound {
				t.Fatalf("LoadRemote() Found = %v, want %v", cfg.Found, tt.wantFound)
			}
			result, err := scan.Collect(snapshot, todotype.DefaultPolicy(), nil)
			if err != nil {
				t.Fatalf("scan.Collect() unexpected error: %v", err)
			}
			if len(result.TODOs) != 1 || len(result.Warnings) != 0 {
				t.Fatalf("scan.Collect() = %+v, want one TODO and no warnings", result)
			}

			counts := map[string]int{
				"metadata GraphQL": int(metadataRequests.Load()),
				"config GraphQL":   int(configRequests.Load()),
				"compare REST":     len(diffClient.requestsSnapshot()),
				"contents REST":    len(contents.requestsSnapshot()),
			}
			want := map[string]int{"metadata GraphQL": 1, "config GraphQL": 1, "compare REST": 1, "contents REST": 1}
			if !reflect.DeepEqual(counts, want) {
				t.Fatalf("request counts = %v, want %v", counts, want)
			}
			wantContents := []fakeRESTRequest{{method: http.MethodGet, path: "repos/fork/repo/contents/foo.go?ref=" + testHeadSHA}}
			if got := contents.requestsSnapshot(); !reflect.DeepEqual(got, wantContents) {
				t.Fatalf("contents requests = %v, want %v", got, wantContents)
			}
		})
	}
}

func TestCredentialsResolveEachHostOnce(t *testing.T) {
	t.Parallel()
	var lookups []string
	creds := &credentials{
		defaultHost: func() (string, string) { return "github.com", "default" },
		tokenForHost: func(host string) (string, string) {
			lookups = append(lookups, host)
			return "token-for-" + host, "GH_TOKEN"
		},
	}

	first := creds.options("", rawContentsAccept)
	second := creds.options("", "")
	enterprise := creds.options("ghe.example.com", compareDiffAccept)
	creds.options("ghe.example.com", "")

	if !reflect.DeepEqual(lookups, []string{"github.com", "ghe.example.com"}) {
		t.Fatalf("token lookups = %q, want one per host", lookups)
	}
	if first.Host != "" || first.AuthToken != "token-for-github.com" || !first.LogIgnoreEnv || first.Headers["Accept"] != rawContentsAccept {
		t.Fatalf("default-host options = %+v", first)
	}
	if second.Headers != nil || second.AuthToken != "token-for-github.com" {
		t.Fatalf("GraphQL options = %+v, want shared token and no Accept override", second)
	}
	if enterprise.Host != "ghe.example.com" || enterprise.AuthToken != "token-for-ghe.example.com" || enterprise.Headers["Accept"] != compareDiffAccept {
		t.Fatalf("enterprise options = %+v", enterprise)
	}
}
