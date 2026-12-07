package github

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Suree33/gh-pr-todo/internal/config"
	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/auth"
)

const scanMetadataQuery = `query($owner:String!,$name:String!,$number:Int!){` +
	`repository(owner:$owner,name:$name){nameWithOwner url defaultBranchRef{name} ` +
	`pullRequest(number:$number){baseRefName baseRefOid headRefOid headRepository{name} headRepositoryOwner{login}}}}`

var (
	// prNumberPattern accepts the plain PR numbers gh resolves without
	// consulting git, small enough for a GraphQL Int.
	prNumberPattern = regexp.MustCompile(`^[1-9][0-9]{0,8}$`)
	repoNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// graphQLTarget reports whether repo and pr name one pull request exactly
// as gh would resolve it: an explicit [HOST/]OWNER/REPO and a plain number.
// Other forms (current branch, branch names, URLs) need gh's own resolution.
func graphQLTarget(repo, pr string) (host, owner, name string, number int, ok bool) {
	if !prNumberPattern.MatchString(pr) {
		return "", "", "", 0, false
	}
	parts := strings.Split(repo, "/")
	if len(parts) == 3 {
		host, parts = parts[0], parts[1:]
		if host == "" || host != auth.NormalizeHostname(host) {
			return "", "", "", 0, false
		}
	}
	if len(parts) != 2 || !repoNamePattern.MatchString(parts[0]) || !repoNamePattern.MatchString(parts[1]) {
		return "", "", "", 0, false
	}
	number, _ = strconv.Atoi(pr)
	return host, parts[0], parts[1], number, true
}

// fetchMetaGraphQL loads PR and repository metadata in one in-process
// GraphQL request. ok is false whenever the target needs gh's resolution or
// the request fails, so the caller falls back to the gh CLI and reports
// exactly the errors gh reports.
func (c *Client) fetchMetaGraphQL(repo, pr string) (prMeta, repoMeta, bool) {
	host, owner, name, number, ok := graphQLTarget(repo, pr)
	if !ok {
		return prMeta{}, repoMeta{}, false
	}
	client, err := c.graphQLClientForHost(host)
	if err != nil {
		return prMeta{}, repoMeta{}, false
	}

	var response struct {
		Repository *struct {
			repoMeta
			PullRequest *prMeta `json:"pullRequest"`
		} `json:"repository"`
	}
	variables := map[string]interface{}{"owner": owner, "name": name, "number": number}
	if err := client.Do(scanMetadataQuery, variables, &response); err != nil {
		return prMeta{}, repoMeta{}, false
	}
	if response.Repository == nil || response.Repository.PullRequest == nil {
		return prMeta{}, repoMeta{}, false
	}
	return *response.Repository.PullRequest, response.Repository.repoMeta, true
}

const configEntryFields = `mode object{__typename ... on Blob{oid text isBinary isTruncated}}`

const (
	regularFileMode    = 0o100644
	executableFileMode = 0o100755
)

type treeEntry struct {
	Mode   int `json:"mode"`
	Object *struct {
		OID         string  `json:"oid"`
		Text        *string `json:"text"`
		IsBinary    bool    `json:"isBinary"`
		IsTruncated bool    `json:"isTruncated"`
	} `json:"object"`
}

// lookup returns the file contents only when GraphQL returned the exact bytes
// the REST contents API would: a regular file whose text hashes to its blob
// id. Symlinks, submodules, directories, binary or truncated blobs, and text
// GraphQL re-encoded stay unknown and are fetched over REST.
func (e treeEntry) lookup() config.RemoteFileLookup {
	if e.Mode != regularFileMode && e.Mode != executableFileMode {
		return config.RemoteFileLookup{}
	}
	if e.Object == nil || e.Object.Text == nil || e.Object.IsBinary || e.Object.IsTruncated {
		return config.RemoteFileLookup{}
	}
	data := []byte(*e.Object.Text)
	if gitBlobOID(data) != e.Object.OID {
		return config.RemoteFileLookup{}
	}
	return config.RemoteFileLookup{State: config.RemoteLookupFound, Data: data}
}

func gitBlobOID(data []byte) string {
	hash := sha1.New()
	fmt.Fprintf(hash, "blob %d\x00", len(data))
	hash.Write(data)
	return hex.EncodeToString(hash.Sum(nil))
}

type revisionNode struct {
	Object map[string]json.RawMessage `json:"object"`
}

type configRevision struct {
	owner, name, ref string
	files            []int
}

func (c *Client) lookupFilesAtRefs(files []config.RemoteFile) []config.RemoteFileLookup {
	lookups := make([]config.RemoteFileLookup, len(files))
	var hosts []string
	byHost := make(map[string][]int)
	for i, file := range files {
		host, _ := splitHostRepo(file.Repo)
		if _, ok := byHost[host]; !ok {
			hosts = append(hosts, host)
		}
		byHost[host] = append(byHost[host], i)
	}
	for _, host := range hosts {
		c.lookupHostFiles(host, files, byHost[host], lookups)
	}
	return lookups
}

// lookupHostFiles resolves files on one host with a single GraphQL query that
// has one aliased repository field per (repository, revision) and one aliased
// file field per path. Results it cannot vouch for stay RemoteLookupUnknown.
func (c *Client) lookupHostFiles(host string, files []config.RemoteFile, indexes []int, lookups []config.RemoteFileLookup) {
	var revisions []*configRevision
	byRevision := make(map[[2]string]*configRevision)
	for _, i := range indexes {
		key := [2]string{files[i].Repo, files[i].Ref}
		revision, ok := byRevision[key]
		if !ok {
			_, repoPath := splitHostRepo(files[i].Repo)
			owner, name, _ := strings.Cut(repoPath, "/")
			revision = &configRevision{owner: owner, name: name, ref: files[i].Ref}
			byRevision[key] = revision
			revisions = append(revisions, revision)
		}
		revision.files = append(revision.files, i)
	}

	var declarations []string
	var selections strings.Builder
	variables := make(map[string]interface{})
	expectedMissing := make(map[string]bool)
	for r, revision := range revisions {
		owner, name, ref := fmt.Sprintf("o%d", r), fmt.Sprintf("n%d", r), fmt.Sprintf("e%d", r)
		variables[owner], variables[name], variables[ref] = revision.owner, revision.name, revision.ref
		declarations = append(declarations, "$"+owner+":String!", "$"+name+":String!", "$"+ref+":String!")
		fmt.Fprintf(&selections, `r%d:repository(owner:$%s,name:$%s){object(expression:$%s){__typename ... on Commit{`, r, owner, name, ref)
		for f, i := range revision.files {
			path := fmt.Sprintf("p%d_%d", r, f)
			variables[path] = files[i].Path
			declarations = append(declarations, "$"+path+":String!")
			fmt.Fprintf(&selections, `f%d:file(path:$%s){%s}`, f, path, configEntryFields)
			expectedMissing[fmt.Sprintf("r%d/object/f%d", r, f)] = true
		}
		selections.WriteString("}}}")
	}
	query := "query(" + strings.Join(declarations, ",") + "){" + selections.String() + "}"

	client, err := c.graphQLClientForHost(host)
	if err != nil {
		return
	}
	response := make(map[string]*revisionNode)
	if err := client.Do(query, variables, &response); err != nil && !onlyMissingFiles(err, expectedMissing) {
		return
	}

	for r, revision := range revisions {
		node := response[fmt.Sprintf("r%d", r)]
		if node == nil {
			continue
		}
		if node.Object == nil {
			// The revision does not exist; the REST contents API answers 404.
			for _, i := range revision.files {
				lookups[i] = config.RemoteFileLookup{State: config.RemoteLookupMissing}
			}
			continue
		}
		if string(node.Object["__typename"]) != `"Commit"` {
			continue
		}
		for f, i := range revision.files {
			var entry *treeEntry
			if err := json.Unmarshal(node.Object[fmt.Sprintf("f%d", f)], &entry); err != nil {
				continue
			}
			if entry == nil {
				lookups[i] = config.RemoteFileLookup{State: config.RemoteLookupMissing}
				continue
			}
			lookups[i] = entry.lookup()
		}
	}
}

// onlyMissingFiles reports whether err is a GraphQL error whose every item is
// a NOT_FOUND for one of the queried file fields. GitHub reports a missing
// path that way alongside a null field; anything else invalidates the batch.
func onlyMissingFiles(err error, expected map[string]bool) bool {
	var graphQLErr *api.GraphQLError
	if !errors.As(err, &graphQLErr) {
		return false
	}
	for _, item := range graphQLErr.Errors {
		path := make([]string, len(item.Path))
		for i, segment := range item.Path {
			path[i] = fmt.Sprint(segment)
		}
		if item.Type != "NOT_FOUND" || !expected[strings.Join(path, "/")] {
			return false
		}
	}
	return true
}
