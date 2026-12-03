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

		cfg, found, err := loadRemoteRef(fetcher, candidate.repo, candidate.ref, candidate.scope)
		if err != nil {
			return Config{}, err
		}
		if found {
			return cfg, nil
		}
	}

	return Config{}, nil
}

func loadRemoteRef(fetcher RemoteConfigFetcher, repoName, ref, scope string) (Config, bool, error) {
	for _, path := range []string{".github/gh-pr-todo.yml", ".gh-pr-todo.yml"} {
		data, found, err := fetcher.FetchFileAtRef(repoName, path, ref)
		if err != nil {
			return Config{}, false, fmt.Errorf("fetching %s from %s at %s (%s): %w", path, repoName, ref, scope, err)
		}
		if found {
			source := fmt.Sprintf("%s:%s:%s", repoName, ref, path)
			cfg, err := Parse(data, source)
			if err != nil {
				return Config{}, true, err
			}
			return cfg, true, nil
		}
	}
	return Config{}, false, nil
}
