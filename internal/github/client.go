// Package github wraps the `gh` CLI and GitHub REST and GraphQL APIs to fetch
// pull request diffs and file contents.
package github

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/Suree33/gh-pr-todo/internal/config"
	"github.com/cli/go-gh/v2"
	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/auth"
)

const maxConcurrentFileFetches = 8

const rawContentsAccept = "application/vnd.github.raw+json"
const compareDiffAccept = "application/vnd.github.diff"

// ExecFunc executes a gh CLI invocation.
type ExecFunc func(args ...string) (bytes.Buffer, bytes.Buffer, error)

// RESTClient is the subset of the GitHub REST client used by this package.
type RESTClient interface {
	Request(method, path string, body io.Reader) (*http.Response, error)
}

// RESTClientFactory creates a REST client for host.
type RESTClientFactory func(host string) (RESTClient, error)

// GraphQLClient is the subset of the GitHub GraphQL client used by this package.
type GraphQLClient interface {
	Do(query string, variables map[string]interface{}, response interface{}) error
}

// GraphQLClientFactory creates a GraphQL client for host.
type GraphQLClientFactory func(host string) (GraphQLClient, error)

// Client creates scan snapshots through injected gh, REST, and GraphQL
// dependencies. In-process API requests are the fast path; the gh CLI is the
// fallback whenever they fail, so failures report exactly what gh reports.
type Client struct {
	exec                 ExecFunc
	restClientFactory    RESTClientFactory
	diffClientFactory    RESTClientFactory
	graphQLClientFactory GraphQLClientFactory

	clientsMu      sync.Mutex
	restClients    map[string]RESTClient
	diffClients    map[string]RESTClient
	graphQLClients map[string]GraphQLClient
}

// Option configures a Client.
type Option func(*Client)

// WithExec overrides gh CLI execution.
func WithExec(exec ExecFunc) Option {
	return func(c *Client) {
		c.exec = exec
	}
}

// WithRESTClientFactory overrides construction of the REST client that fetches
// raw file contents.
func WithRESTClientFactory(factory RESTClientFactory) Option {
	return func(c *Client) {
		c.restClientFactory = factory
	}
}

// WithDiffClientFactory overrides construction of the REST client that fetches
// compare diffs.
func WithDiffClientFactory(factory RESTClientFactory) Option {
	return func(c *Client) {
		c.diffClientFactory = factory
	}
}

// WithGraphQLClientFactory overrides GraphQL client construction.
func WithGraphQLClientFactory(factory GraphQLClientFactory) Option {
	return func(c *Client) {
		c.graphQLClientFactory = factory
	}
}

// credentials resolves each host's token once per Client so the REST, diff,
// and GraphQL clients share one lookup. For keyring-stored tokens go-gh runs
// `gh auth token`, which would otherwise happen once per client.
type credentials struct {
	mu           sync.Mutex
	tokens       map[string]string
	defaultHost  func() (string, string)
	tokenForHost func(host string) (string, string)
}

func newCredentials() *credentials {
	return &credentials{defaultHost: auth.DefaultHost, tokenForHost: auth.TokenForHost}
}

func (c *credentials) options(host, accept string) api.ClientOptions {
	options := api.ClientOptions{Host: host, LogIgnoreEnv: true}
	if accept != "" {
		options.Headers = map[string]string{"Accept": accept}
	}

	tokenHost := host
	if tokenHost == "" {
		tokenHost, _ = c.defaultHost()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tokens == nil {
		c.tokens = make(map[string]string)
	}
	token, ok := c.tokens[tokenHost]
	if !ok {
		token, _ = c.tokenForHost(tokenHost)
		c.tokens[tokenHost] = token
	}
	options.AuthToken = token
	return options
}

func (c *credentials) restClientFactory(accept string) RESTClientFactory {
	return func(host string) (RESTClient, error) {
		return api.NewRESTClient(c.options(host, accept))
	}
}

func (c *credentials) graphQLClient(host string) (GraphQLClient, error) {
	return api.NewGraphQLClient(c.options(host, ""))
}

// NewClient returns a GitHub client using the real gh CLI and GitHub APIs.
func NewClient(options ...Option) *Client {
	creds := newCredentials()
	client := &Client{
		exec:                 gh.Exec,
		restClientFactory:    creds.restClientFactory(rawContentsAccept),
		diffClientFactory:    creds.restClientFactory(compareDiffAccept),
		graphQLClientFactory: creds.graphQLClient,
	}
	for _, option := range options {
		option(client)
	}
	return client
}

func cachedClient[T any](mu *sync.Mutex, cache *map[string]T, host string, factory func(string) (T, error)) (T, error) {
	mu.Lock()
	defer mu.Unlock()

	if *cache == nil {
		*cache = make(map[string]T)
	}
	if client, ok := (*cache)[host]; ok {
		return client, nil
	}

	client, err := factory(host)
	if err != nil {
		var zero T
		return zero, err
	}
	(*cache)[host] = client
	return client, nil
}

func (c *Client) restClientForHost(host string) (RESTClient, error) {
	return cachedClient(&c.clientsMu, &c.restClients, host, c.restClientFactory)
}

func (c *Client) diffClientForHost(host string) (RESTClient, error) {
	return cachedClient(&c.clientsMu, &c.diffClients, host, c.diffClientFactory)
}

func (c *Client) graphQLClientForHost(host string) (GraphQLClient, error) {
	return cachedClient(&c.clientsMu, &c.graphQLClients, host, c.graphQLClientFactory)
}

type prMeta struct {
	BaseRefName    string `json:"baseRefName"`
	BaseRefOid     string `json:"baseRefOid"`
	HeadRefOid     string `json:"headRefOid"`
	HeadRepository struct {
		NameWithOwner string `json:"nameWithOwner"`
		Owner         struct {
			Login string `json:"login"`
		} `json:"owner"`
		Name string `json:"name"`
	} `json:"headRepository"`
	HeadRepositoryOwner struct {
		Login string `json:"login"`
	} `json:"headRepositoryOwner"`
}

type repoMeta struct {
	DefaultBranchRef struct {
		Name string `json:"name"`
	} `json:"defaultBranchRef"`
	NameWithOwner string `json:"nameWithOwner"`
	URL           string `json:"url"`
}

// Snapshot is a scan-scoped view of one pull request. The first use loads PR
// and repository metadata once; every subsequent diff, content, and config
// lookup uses the revisions captured in that metadata.
type Snapshot struct {
	client *Client
	repo   string
	pr     string

	refsOnce sync.Once
	refs     config.RemoteConfigRefs
	refsErr  error

	diffOnce    sync.Once
	diff        string
	diffWarning string
	diffErr     error
}

// NewSnapshot returns a scan snapshot for repo and pr. Metadata loading is
// lazy so local config resolution does not add a network dependency.
func (c *Client) NewSnapshot(repo, pr string) *Snapshot {
	return &Snapshot{client: c, repo: repo, pr: pr}
}

func (s *Snapshot) loadRefs() (config.RemoteConfigRefs, error) {
	s.refsOnce.Do(func() {
		s.refs, s.refsErr = s.client.fetchSnapshotRefs(s.repo, s.pr)
	})
	return s.refs, s.refsErr
}

func (c *Client) fetchSnapshotRefs(repo, pr string) (config.RemoteConfigRefs, error) {
	refs := config.RemoteConfigRefs{}

	prView, repoView, ok := c.fetchMetaGraphQL(repo, pr)
	if !ok {
		var err error
		prView, repoView, err = c.fetchMetaWithGH(repo, pr)
		if err != nil {
			return refs, err
		}
	}

	host := snapshotHost(repo, repoView.URL)
	refs.DefaultBranchRef = repoView.DefaultBranchRef.Name
	refs.DefaultRepo = withHost(host, repoView.NameWithOwner)
	refs.BaseRepo = refs.DefaultRepo
	refs.BaseBranchRef = prView.BaseRefName
	refs.BaseRefOid = prView.BaseRefOid
	refs.HeadRefOid = prView.HeadRefOid
	refs.HeadRepo = withHost(host, prView.headRepositoryNameWithOwner())

	if refs.HeadRepo == "" || refs.HeadRefOid == "" {
		return refs, fmt.Errorf("could not determine PR head")
	}
	if refs.BaseRepo == "" {
		return refs, fmt.Errorf("could not determine PR base repository")
	}
	if refs.BaseRefOid == "" {
		return refs, fmt.Errorf("could not determine PR base revision")
	}
	return refs, nil
}

// fetchMetaWithGH loads PR and repository metadata through `gh pr view` and
// `gh repo view`, which resolve every target form gh supports (current
// branch, branch names, URLs). Both run concurrently; a PR lookup failure is
// reported first, as when they ran in sequence.
func (c *Client) fetchMetaWithGH(repo, pr string) (prMeta, repoMeta, error) {
	var repoView repoMeta
	var repoErr error
	repoDone := make(chan struct{})
	go func() {
		defer close(repoDone)
		repoView, repoErr = c.fetchRepoMeta(repo)
	}()

	prView, prErr := c.fetchPRMeta(repo, pr)
	<-repoDone
	if prErr != nil {
		return prView, repoView, prErr
	}
	return prView, repoView, repoErr
}

func (c *Client) fetchRepoMeta(repo string) (repoMeta, error) {
	args := []string{"repo", "view"}
	if repo != "" {
		args = append(args, repo)
	}
	args = append(args, "--json", "defaultBranchRef,nameWithOwner,url")
	var meta repoMeta
	out, _, err := c.exec(args...)
	if err != nil {
		return meta, err
	}
	err = json.Unmarshal(out.Bytes(), &meta)
	return meta, err
}

func snapshotHost(repo, repoURL string) string {
	host, _ := splitHostRepo(repo)
	if host == "" {
		if parsed, err := url.Parse(repoURL); err == nil {
			host = parsed.Host
		}
	}
	if strings.EqualFold(host, "github.com") {
		return ""
	}
	return host
}

// FetchRemoteConfigRefs returns the pinned refs for remote config loading.
func (s *Snapshot) FetchRemoteConfigRefs() (config.RemoteConfigRefs, error) {
	return s.loadRefs()
}

func readResponse(response *http.Response, err error) (data []byte, readErr error) {
	if err != nil {
		return nil, err
	}
	if response == nil || response.Body == nil {
		return nil, fmt.Errorf("REST client returned an empty response")
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			readErr = errors.Join(readErr, fmt.Errorf("closing REST response body: %w", closeErr))
		}
	}()
	return io.ReadAll(response.Body)
}

func (c *Client) fetchRawFileContent(client RESTClient, repo, path, ref string) ([]byte, error) {
	_, repoPath := splitHostRepo(repo)
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	apiPath := fmt.Sprintf("repos/%s/contents/%s?ref=%s", repoPath, strings.Join(segments, "/"), url.QueryEscape(ref))
	return readResponse(client.Request(http.MethodGet, apiPath, nil))
}

func isRESTNotFound(err error) bool {
	var httpErr *api.HTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound
}

// FetchFileAtRef fetches a file from the repository at a specific ref.
// Returns (nil, false, nil) when the file is not found (404).
func (c *Client) FetchFileAtRef(repo, path, ref string) ([]byte, bool, error) {
	host, _ := splitHostRepo(repo)
	client, err := c.restClientForHost(host)
	if err != nil {
		return nil, false, fmt.Errorf("fetching %s from %s at %s: %w", path, repo, ref, err)
	}

	data, err := c.fetchRawFileContent(client, repo, path, ref)
	if err != nil {
		if isRESTNotFound(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("fetching %s from %s at %s: %w", path, repo, ref, err)
	}
	return data, true, nil
}

// FetchFileAtRef fetches a file through the snapshot's shared REST clients.
func (s *Snapshot) FetchFileAtRef(repo, path, ref string) ([]byte, bool, error) {
	return s.client.FetchFileAtRef(repo, path, ref)
}

// LookupFilesAtRefs resolves every candidate config file in one GraphQL
// request per host. It implements config.RemoteConfigBatchFetcher.
func (s *Snapshot) LookupFilesAtRefs(files []config.RemoteFile) []config.RemoteFileLookup {
	return s.client.lookupFilesAtRefs(files)
}

func splitHostRepo(repo string) (string, string) {
	parts := strings.Split(repo, "/")
	if len(parts) == 3 {
		return parts[0], parts[1] + "/" + parts[2]
	}
	return "", repo
}

func withHost(host, repo string) string {
	if host == "" || repo == "" {
		return repo
	}
	return host + "/" + repo
}

func (m prMeta) headRepositoryNameWithOwner() string {
	if m.HeadRepository.NameWithOwner != "" {
		return m.HeadRepository.NameWithOwner
	}
	owner := m.HeadRepositoryOwner.Login
	if owner == "" {
		owner = m.HeadRepository.Owner.Login
	}
	if owner == "" || m.HeadRepository.Name == "" {
		return ""
	}
	return owner + "/" + m.HeadRepository.Name
}

func (c *Client) fetchPRMeta(repo, pr string) (prMeta, error) {
	fields := "baseRefName,baseRefOid,headRefOid,headRepository,headRepositoryOwner"
	args := []string{"pr", "view", "--json", fields}
	if repo != "" {
		args = append(args, "-R", repo)
	}
	if pr != "" {
		args = append(args, pr)
	}
	var meta prMeta
	out, _, err := c.exec(args...)
	if err != nil {
		return meta, err
	}
	err = json.Unmarshal(out.Bytes(), &meta)
	return meta, err
}

// PrefetchDiff starts fetching the diff in the background so it overlaps
// with remote config loading. FetchDiff returns the same result and never
// fetches twice.
func (s *Snapshot) PrefetchDiff() {
	go s.loadDiff()
}

func (s *Snapshot) loadDiff() {
	s.diffOnce.Do(func() {
		s.diff, s.diffWarning, s.diffErr = s.fetchDiff()
	})
}

// FetchDiff fetches the pull request diff between the snapshot's pinned base
// and head revisions. A non-empty second return value is stderr produced by gh
// despite a successful fetch; callers decide how to report it.
func (s *Snapshot) FetchDiff() (string, string, error) {
	s.loadDiff()
	return s.diff, s.diffWarning, s.diffErr
}

func (s *Snapshot) fetchDiff() (string, string, error) {
	refs, err := s.loadRefs()
	if err != nil {
		return "", "", err
	}

	host, repoPath := splitHostRepo(refs.BaseRepo)
	apiPath := fmt.Sprintf("repos/%s/compare/%s...%s", repoPath, refs.BaseRefOid, refs.HeadRefOid)
	if diff, ok := s.client.fetchDiffInProcess(host, apiPath); ok {
		return diff, "", nil
	}

	args := []string{"api"}
	if host != "" {
		args = append(args, "--hostname", host)
	}
	args = append(args, "-H", "Accept: "+compareDiffAccept, apiPath)
	stdOut, stdErr, err := s.client.exec(args...)
	if err != nil {
		if msg := strings.TrimSpace(stdErr.String()); msg != "" {
			return "", "", fmt.Errorf("%s", msg)
		}
		return "", "", err
	}
	return stdOut.String(), stdErr.String(), nil
}

// fetchDiffInProcess fetches the compare diff with the in-process REST
// client. ok is false on any failure so the caller can retry through
// `gh api`, which reports errors the way earlier versions did.
func (c *Client) fetchDiffInProcess(host, apiPath string) (string, bool) {
	client, err := c.diffClientForHost(host)
	if err != nil {
		return "", false
	}
	data, err := readResponse(client.Request(http.MethodGet, apiPath, nil))
	if err != nil {
		return "", false
	}
	return string(data), true
}

// FetchFilesAtPRHead fetches the contents of paths at the snapshot's pinned
// PR head revision. It returns partial contents together with an error when
// some fetches fail.
func (s *Snapshot) FetchFilesAtPRHead(paths []string) (map[string][]byte, error) {
	files := make(map[string][]byte, len(paths))
	if len(paths) == 0 {
		return files, nil
	}

	refs, err := s.loadRefs()
	if err != nil {
		return nil, err
	}
	host, _ := splitHostRepo(refs.HeadRepo)
	client, err := s.client.restClientForHost(host)
	if err != nil {
		return files, fmt.Errorf("creating GitHub REST client: %w", err)
	}

	failures := make(map[string]error)
	type fetchResult struct {
		path string
		data []byte
		err  error
	}
	results := make(chan fetchResult, len(paths))
	semaphore := make(chan struct{}, maxConcurrentFileFetches)
	for _, p := range paths {
		go func(path string) {
			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			data, err := s.client.fetchRawFileContent(client, refs.HeadRepo, path, refs.HeadRefOid)
			results <- fetchResult{path: path, data: data, err: err}
		}(p)
	}
	for range paths {
		result := <-results
		if result.err != nil {
			failures[result.path] = result.err
			continue
		}
		files[result.path] = result.data
	}
	if len(failures) > 0 {
		errs := make([]error, 0, len(failures))
		for _, path := range paths {
			if err, failed := failures[path]; failed {
				errs = append(errs, fmt.Errorf("%q: %w", path, err))
			}
		}
		return files, fmt.Errorf("failed to fetch %d changed file(s): %w", len(failures), errors.Join(errs...))
	}

	return files, nil
}
