// Package github wraps the `gh` CLI and GitHub REST API to fetch pull request diffs and file contents.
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

// Client creates scan snapshots through injected gh and REST dependencies.
type Client struct {
	exec              ExecFunc
	restClientFactory RESTClientFactory
	restClientsMu     sync.Mutex
	restClients       map[string]RESTClient
}

// Option configures a Client.
type Option func(*Client)

// WithExec overrides gh CLI execution.
func WithExec(exec ExecFunc) Option {
	return func(c *Client) {
		c.exec = exec
	}
}

// WithRESTClientFactory overrides REST client construction.
func WithRESTClientFactory(factory RESTClientFactory) Option {
	return func(c *Client) {
		c.restClientFactory = factory
	}
}

func defaultRESTClient(host string) (RESTClient, error) {
	options := api.ClientOptions{
		Headers:      map[string]string{"Accept": rawContentsAccept},
		LogIgnoreEnv: true,
	}
	if host != "" {
		options.Host = host
	}
	return api.NewRESTClient(options)
}

// NewClient returns a GitHub client using the real gh CLI and REST API.
func NewClient(options ...Option) *Client {
	client := &Client{
		exec:              gh.Exec,
		restClientFactory: defaultRESTClient,
		restClients:       make(map[string]RESTClient),
	}
	for _, option := range options {
		option(client)
	}
	return client
}

func (c *Client) restClientForHost(host string) (RESTClient, error) {
	c.restClientsMu.Lock()
	defer c.restClientsMu.Unlock()

	if c.restClients == nil {
		c.restClients = make(map[string]RESTClient)
	}
	if client, ok := c.restClients[host]; ok {
		return client, nil
	}

	client, err := c.restClientFactory(host)
	if err != nil {
		return nil, err
	}
	c.restClients[host] = client
	return client, nil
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

	prView, err := c.fetchPRMeta(repo, pr)
	if err != nil {
		return refs, err
	}
	repoView, err := c.fetchRepoMeta(repo)
	if err != nil {
		return refs, err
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

func (c *Client) fetchRawFileContent(client RESTClient, repo, path, ref string) (data []byte, err error) {
	_, repoPath := splitHostRepo(repo)
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	apiPath := fmt.Sprintf("repos/%s/contents/%s?ref=%s", repoPath, strings.Join(segments, "/"), url.QueryEscape(ref))
	response, err := client.Request(http.MethodGet, apiPath, nil)
	if err != nil {
		return nil, err
	}
	if response == nil || response.Body == nil {
		return nil, fmt.Errorf("REST client returned an empty response")
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("closing REST response body: %w", closeErr))
		}
	}()
	return io.ReadAll(response.Body)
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

// FetchDiff fetches the pull request diff between the snapshot's pinned base
// and head revisions. A non-empty second return value is stderr produced by gh
// despite a successful fetch; callers decide how to report it.
func (s *Snapshot) FetchDiff() (string, string, error) {
	refs, err := s.loadRefs()
	if err != nil {
		return "", "", err
	}

	host, repoPath := splitHostRepo(refs.BaseRepo)
	args := []string{"api"}
	if host != "" {
		args = append(args, "--hostname", host)
	}
	args = append(args,
		"-H", "Accept: "+compareDiffAccept,
		fmt.Sprintf("repos/%s/compare/%s...%s", repoPath, refs.BaseRefOid, refs.HeadRefOid),
	)
	stdOut, stdErr, err := s.client.exec(args...)
	if err != nil {
		if msg := strings.TrimSpace(stdErr.String()); msg != "" {
			return "", "", fmt.Errorf("%s", msg)
		}
		return "", "", err
	}
	return stdOut.String(), stdErr.String(), nil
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
