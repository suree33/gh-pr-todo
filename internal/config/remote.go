package config

import (
	"fmt"
)

// RemoteConfigFetcher is the interface for fetching remote config files
// from a pinned repository snapshot.
type RemoteConfigFetcher interface {
	// FetchRemoteConfigRefs returns the snapshot refs for remote config loading.
	FetchRemoteConfigRefs() (RemoteConfigRefs, error)
	// FetchFileAtRef fetches a file from the given repo at a specific ref.
	// Returns (nil, false, nil) if the file is not found (404).
	FetchFileAtRef(repo, path, ref string) ([]byte, bool, error)
}

// RemoteFile identifies one candidate config file at a repository revision.
type RemoteFile struct {
	Repo string
	Ref  string
	Path string
}

// RemoteLookupState is what a batch lookup established about one RemoteFile.
type RemoteLookupState int

const (
	// RemoteLookupUnknown means the batch lookup could not decide; the file is
	// fetched on its own with FetchFileAtRef.
	RemoteLookupUnknown RemoteLookupState = iota
	// RemoteLookupMissing means the file does not exist at the revision.
	RemoteLookupMissing
	// RemoteLookupFound means the file exists and Data holds its contents.
	RemoteLookupFound
)

// RemoteFileLookup is the batch lookup result for one RemoteFile.
type RemoteFileLookup struct {
	State RemoteLookupState
	Data  []byte
}

// RemoteConfigBatchFetcher is an optional RemoteConfigFetcher extension that
// resolves every candidate config file in one round trip. It returns one
// lookup per file, in order. Files it reports as RemoteLookupUnknown are
// fetched one at a time with FetchFileAtRef, so errors and precedence are the
// same as without batching.
type RemoteConfigBatchFetcher interface {
	LookupFilesAtRefs(files []RemoteFile) []RemoteFileLookup
}

// RemoteConfigRefs holds repository references used for remote config loading.
type RemoteConfigRefs struct {
	DefaultBranchRef string // e.g. "main"
	DefaultRepo      string // e.g. "owner/repo"
	BaseBranchRef    string // e.g. "main" (empty if no PR)
	BaseRefOid       string // e.g. "abc123def" (empty if no PR)
	BaseRepo         string // e.g. "owner/repo" (empty if no PR)
	HeadRefOid       string // e.g. "abc123def" (empty if no PR)
	HeadRepo         string // e.g. "forkuser/repo" (empty if no PR)
}

// RemoteOptions controls which remote revisions are trusted as config sources.
type RemoteOptions struct {
	// UseHeadConfig lets the PR head revision's config take precedence over
	// the base revision's. Off by default so a PR cannot loosen its own checks.
	UseHeadConfig bool
}

var remoteConfigPaths = []string{".github/gh-pr-todo.yml", ".gh-pr-todo.yml"}

// LoadRemote loads config files from remote repository references.
// Precedence: PR base > default branch, with PR head first only when
// opts.UseHeadConfig is set. Within each scope, .github/gh-pr-todo.yml
// replaces .gh-pr-todo.yml entirely.
func LoadRemote(fetcher RemoteConfigFetcher, opts RemoteOptions) (Config, error) {
	refs, err := fetcher.FetchRemoteConfigRefs()
	if err != nil {
		return Config{}, fmt.Errorf("fetching remote refs: %w", err)
	}

	defaultRef := refs.DefaultBranchRef
	if refs.DefaultRepo == refs.BaseRepo && refs.DefaultBranchRef == refs.BaseBranchRef {
		defaultRef = refs.BaseRefOid
	}

	type candidate struct {
		repo  string
		ref   string
		scope string
	}
	candidates := make([]candidate, 0, 3)
	if opts.UseHeadConfig {
		candidates = append(candidates, candidate{repo: refs.HeadRepo, ref: refs.HeadRefOid, scope: "head"})
	}
	candidates = append(candidates,
		candidate{repo: refs.BaseRepo, ref: refs.BaseRefOid, scope: "base"},
		candidate{repo: refs.DefaultRepo, ref: defaultRef, scope: "default"},
	)

	// files lists every candidate path in precedence order; the first one
	// that exists wins.
	files := make([]RemoteFile, 0, len(candidates)*len(remoteConfigPaths))
	scopes := make([]string, 0, cap(files))
	type repoRef struct{ repo, ref string }
	seen := make(map[repoRef]struct{}, len(candidates))
	for _, candidate := range candidates {
		if candidate.repo == "" || candidate.ref == "" {
			continue
		}
		key := repoRef{repo: candidate.repo, ref: candidate.ref}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}

		for _, path := range remoteConfigPaths {
			files = append(files, RemoteFile{Repo: candidate.repo, Ref: candidate.ref, Path: path})
			scopes = append(scopes, candidate.scope)
		}
	}

	lookups := make([]RemoteFileLookup, len(files))
	if batch, ok := fetcher.(RemoteConfigBatchFetcher); ok {
		copy(lookups, batch.LookupFilesAtRefs(files))
	}

	for i, file := range files {
		cfg, found, err := loadRemoteFile(fetcher, file, scopes[i], lookups[i])
		if err != nil {
			return Config{}, err
		}
		if found {
			return cfg, nil
		}
	}

	return Config{}, nil
}

func loadRemoteFile(fetcher RemoteConfigFetcher, file RemoteFile, scope string, lookup RemoteFileLookup) (Config, bool, error) {
	data := lookup.Data
	switch lookup.State {
	case RemoteLookupMissing:
		return Config{}, false, nil
	case RemoteLookupUnknown:
		var found bool
		var err error
		data, found, err = fetcher.FetchFileAtRef(file.Repo, file.Path, file.Ref)
		if err != nil {
			return Config{}, false, fmt.Errorf("fetching %s from %s at %s (%s): %w", file.Path, file.Repo, file.Ref, scope, err)
		}
		if !found {
			return Config{}, false, nil
		}
	}

	source := fmt.Sprintf("%s:%s:%s", file.Repo, file.Ref, file.Path)
	cfg, err := Parse(data, source)
	if err != nil {
		return Config{}, true, err
	}
	return cfg, true, nil
}
