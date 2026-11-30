package config

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Suree33/gh-pr-todo/internal/todotype"
)

// fakeFetcher implements RemoteConfigFetcher for testing.
type fakeFetcher struct {
	refs           RemoteConfigRefs
	refsErr        error
	fileContents   map[string]map[string][]byte // [repo+":"+ref][path]content
	fetchFileError error
	fileCalls      []string
}

func (f *fakeFetcher) FetchRemoteConfigRefs(repo, pr string) (RemoteConfigRefs, error) {
	return f.refs, f.refsErr
}

func (f *fakeFetcher) FetchFileAtRef(repo, path, ref string) ([]byte, bool, error) {
	key := repo + ":" + ref
	f.fileCalls = append(f.fileCalls, key+":"+path)
	if f.fetchFileError != nil {
		return nil, false, f.fetchFileError
	}
	if contents, ok := f.fileContents[key]; ok {
		if data, ok := contents[path]; ok {
			return data, true, nil
		}
	}
	return nil, false, nil
}

func TestLoadRemoteLookupOrder(t *testing.T) {
	run := func(t *testing.T, fetcher *fakeFetcher, wantCalls []string, wantFound bool) {
		t.Helper()
		cfg, err := LoadRemote(fetcher, "owner/repo", "42")
		if err != nil {
			t.Fatalf("LoadRemote() unexpected error: %v", err)
		}
		if !reflect.DeepEqual(fetcher.fileCalls, wantCalls) {
			t.Errorf("file lookups (%d) = %v; want (%d) %v", len(fetcher.fileCalls), fetcher.fileCalls, len(wantCalls), wantCalls)
		}
		if cfg.Found != wantFound {
			t.Errorf("LoadRemote() Found = %v; want %v", cfg.Found, wantFound)
		}
	}

	refs := RemoteConfigRefs{
		HeadRepo: "fork/repo", HeadRefOid: "abc123",
		BaseRepo: "owner/repo", BaseBranchRef: "main",
		DefaultRepo: "owner/repo", DefaultBranchRef: "main",
	}
	headAndBaseCalls := []string{
		"fork/repo:abc123:.github/gh-pr-todo.yml",
		"fork/repo:abc123:.gh-pr-todo.yml",
		"owner/repo:main:.github/gh-pr-todo.yml",
		"owner/repo:main:.gh-pr-todo.yml",
	}
	for _, tt := range []struct {
		name      string
		defRepo   string
		defRef    string
		wantCalls []string
	}{
		{"same repo and ref", "owner/repo", "main", headAndBaseCalls},
		{"same repo and different ref", "owner/repo", "develop", append(headAndBaseCalls,
			"owner/repo:develop:.github/gh-pr-todo.yml", "owner/repo:develop:.gh-pr-todo.yml")},
		{"different repo and same ref", "other/repo", "main", append(headAndBaseCalls,
			"other/repo:main:.github/gh-pr-todo.yml", "other/repo:main:.gh-pr-todo.yml")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fetcher := &fakeFetcher{refs: refs}
			fetcher.refs.DefaultRepo = tt.defRepo
			fetcher.refs.DefaultBranchRef = tt.defRef
			run(t, fetcher, tt.wantCalls, false)
		})
	}

	t.Run("base root config wins over default github config", func(t *testing.T) {
		fetcher := &fakeFetcher{
			refs: refs,
			fileContents: map[string]map[string][]byte{
				"owner/repo:main":    {".gh-pr-todo.yml": []byte("severity:\n  warning:\n    - TODO\n")},
				"owner/repo:develop": {".github/gh-pr-todo.yml": []byte("severity:\n  error:\n    - TODO\n")},
			},
		}
		fetcher.refs.DefaultBranchRef = "develop"
		run(t, fetcher, headAndBaseCalls, true)
	})
}

func TestLoadRemote(t *testing.T) {
	t.Run("fetch refs error returns error", func(t *testing.T) {
		fetcher := &fakeFetcher{refsErr: errors.New("network error")}
		_, err := LoadRemote(fetcher, "owner/repo", "1")
		if err == nil {
			t.Fatal("LoadRemote() expected error, got nil")
		}
	})

	t.Run("no remote config files returns empty", func(t *testing.T) {
		fetcher := &fakeFetcher{
			refs: RemoteConfigRefs{
				DefaultBranchRef: "main",
				DefaultRepo:      "owner/repo",
			},
			fileContents: make(map[string]map[string][]byte),
		}
		cfg, err := LoadRemote(fetcher, "owner/repo", "")
		if err != nil {
			t.Fatalf("LoadRemote() unexpected error: %v", err)
		}
		if len(cfg.Severities) != 0 {
			t.Fatalf("expected empty config, got %v", cfg.Severities)
		}
	})

	t.Run("default branch config applies", func(t *testing.T) {
		fetcher := &fakeFetcher{
			refs: RemoteConfigRefs{
				DefaultBranchRef: "main",
				DefaultRepo:      "owner/repo",
			},
			fileContents: map[string]map[string][]byte{
				"owner/repo:main": {
					".github/gh-pr-todo.yml": []byte("severity:\n  warning:\n    - TODO\n"),
				},
			},
		}
		cfg, err := LoadRemote(fetcher, "owner/repo", "")
		if err != nil {
			t.Fatalf("LoadRemote() unexpected error: %v", err)
		}
		if cfg.Severities["TODO"] != todotype.SeverityWarning {
			t.Fatalf("expected TODO=warning, got %v", cfg.Severities)
		}
	})

	t.Run(".github/gh-pr-todo.yml replaces .gh-pr-todo.yml within same scope", func(t *testing.T) {
		fetcher := &fakeFetcher{
			refs: RemoteConfigRefs{
				DefaultBranchRef: "main",
				DefaultRepo:      "owner/repo",
			},
			fileContents: map[string]map[string][]byte{
				"owner/repo:main": {
					".gh-pr-todo.yml":        []byte("severity:\n  notice:\n    - TODO\n"),
					".github/gh-pr-todo.yml": []byte("severity:\n  warning:\n    - TODO\n"),
				},
			},
		}
		cfg, err := LoadRemote(fetcher, "owner/repo", "")
		if err != nil {
			t.Fatalf("LoadRemote() unexpected error: %v", err)
		}
		// .github/gh-pr-todo.yml replaces .gh-pr-todo.yml within scope
		if cfg.Severities["TODO"] != todotype.SeverityWarning {
			t.Fatalf("expected TODO=warning (.github wins), got %v", cfg.Severities)
		}
		// TODO=notice from .gh-pr-todo.yml should NOT survive
		if len(cfg.Severities) != 1 {
			t.Fatalf("expected exactly 1 severity (TODO=warning), got %v", cfg.Severities)
		}
	})

	t.Run("valid .github config replaces invalid broad config within same scope", func(t *testing.T) {
		fetcher := &fakeFetcher{
			refs: RemoteConfigRefs{
				DefaultBranchRef: "main",
				DefaultRepo:      "owner/repo",
			},
			fileContents: map[string]map[string][]byte{
				"owner/repo:main": {
					".gh-pr-todo.yml":        []byte("severity:\n  critical:\n    - TODO\n"),
					".github/gh-pr-todo.yml": []byte("severity:\n  warning:\n    - TODO\n"),
				},
			},
		}
		cfg, err := LoadRemote(fetcher, "owner/repo", "")
		if err != nil {
			t.Fatalf("LoadRemote() unexpected error: %v", err)
		}
		if cfg.Severities["TODO"] != todotype.SeverityWarning {
			t.Fatalf("expected TODO=warning (.github wins), got %v", cfg.Severities)
		}
	})

	t.Run("PR head replaces base replaces default (whole config)", func(t *testing.T) {
		fetcher := &fakeFetcher{
			refs: RemoteConfigRefs{
				DefaultBranchRef: "main",
				DefaultRepo:      "owner/repo",
				BaseBranchRef:    "release",
				BaseRepo:         "owner/repo",
				HeadRefOid:       "abc123",
				HeadRepo:         "forkuser/repo",
			},
			fileContents: map[string]map[string][]byte{
				"owner/repo:main": {
					".github/gh-pr-todo.yml": []byte("severity:\n  notice:\n    - TODO\n  warning:\n    - FIXME\n"),
				},
				"owner/repo:release": {
					".github/gh-pr-todo.yml": []byte("severity:\n  warning:\n    - TODO\n"),
				},
				"forkuser/repo:abc123": {
					".github/gh-pr-todo.yml": []byte("severity:\n  error:\n    - TODO\n"),
				},
			},
		}
		cfg, err := LoadRemote(fetcher, "owner/repo", "42")
		if err != nil {
			t.Fatalf("LoadRemote() unexpected error: %v", err)
		}
		// Head replaces base which replaced default: only TODO=error, no FIXME
		if cfg.Severities["TODO"] != todotype.SeverityError {
			t.Fatalf("expected TODO=error (head wins), got %v", cfg.Severities)
		}
		// FIXME from default should NOT survive head replacement
		if _, exists := cfg.Severities["FIXME"]; exists {
			t.Fatalf("FIXME should not survive head replacement, but got %v", cfg.Severities["FIXME"])
		}
		if len(cfg.Severities) != 1 {
			t.Fatalf("expected exactly 1 severity (TODO=error), got %v", cfg.Severities)
		}
	})

	t.Run("valid head config replaces invalid default config", func(t *testing.T) {
		fetcher := &fakeFetcher{
			refs: RemoteConfigRefs{
				DefaultBranchRef: "main",
				DefaultRepo:      "owner/repo",
				HeadRefOid:       "abc123",
				HeadRepo:         "forkuser/repo",
			},
			fileContents: map[string]map[string][]byte{
				"owner/repo:main": {
					".github/gh-pr-todo.yml": []byte("severity:\n  critical:\n    - TODO\n"),
				},
				"forkuser/repo:abc123": {
					".github/gh-pr-todo.yml": []byte("severity:\n  error:\n    - TODO\n"),
				},
			},
		}
		cfg, err := LoadRemote(fetcher, "owner/repo", "42")
		if err != nil {
			t.Fatalf("LoadRemote() unexpected error: %v", err)
		}
		if cfg.Severities["TODO"] != todotype.SeverityError {
			t.Fatalf("expected TODO=error from head config, got %v", cfg.Severities)
		}
	})

	t.Run("fetch error returns error", func(t *testing.T) {
		fetcher := &fakeFetcher{
			refs: RemoteConfigRefs{
				DefaultBranchRef: "main",
				DefaultRepo:      "owner/repo",
			},
			fetchFileError: errors.New("network error"),
		}
		_, err := LoadRemote(fetcher, "owner/repo", "")
		if err == nil {
			t.Fatal("LoadRemote() expected error, got nil")
		}
	})

	t.Run("parse error returns source-rich error", func(t *testing.T) {
		fetcher := &fakeFetcher{
			refs: RemoteConfigRefs{
				DefaultBranchRef: "main",
				DefaultRepo:      "owner/repo",
			},
			fileContents: map[string]map[string][]byte{
				"owner/repo:main": {
					".github/gh-pr-todo.yml": []byte("severity:\n  critical:\n    - TODO\n"),
				},
			},
		}
		_, err := LoadRemote(fetcher, "owner/repo", "")
		if err == nil {
			t.Fatal("LoadRemote() expected error, got nil")
		}
		if got := err.Error(); !strings.Contains(got, "owner/repo:main:.github/gh-pr-todo.yml") || !strings.Contains(got, "invalid severity key") {
			t.Fatalf("LoadRemote() error = %q", got)
		}
	})

	t.Run("unknown top-level key in remote config returns source-rich error", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			path string
		}{
			{name: "narrow remote config", path: ".github/gh-pr-todo.yml"},
			{name: "root remote config", path: ".gh-pr-todo.yml"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fetcher := &fakeFetcher{
					refs: RemoteConfigRefs{
						DefaultBranchRef: "main",
						DefaultRepo:      "owner/repo",
					},
					fileContents: map[string]map[string][]byte{
						"owner/repo:main": {
							tc.path: []byte("severty:\n  error:\n    - TODO\n"),
						},
					},
				}
				_, err := LoadRemote(fetcher, "owner/repo", "")
				if err == nil {
					t.Fatalf("LoadRemote() expected error for unknown key in %s, got nil", tc.path)
				}
				wantSource := "owner/repo:main:" + tc.path
				if got := err.Error(); !strings.Contains(got, wantSource) || !strings.Contains(got, "severty") || !strings.Contains(got, "unknown config key") {
					t.Fatalf("LoadRemote() error = %q, want source %q and unknown key", got, wantSource)
				}
			})
		}
	})

	t.Run("multiple YAML documents in remote config return source-rich error", func(t *testing.T) {
		fetcher := &fakeFetcher{
			refs: RemoteConfigRefs{
				DefaultBranchRef: "main",
				DefaultRepo:      "owner/repo",
			},
			fileContents: map[string]map[string][]byte{
				"owner/repo:main": {
					".github/gh-pr-todo.yml": []byte("severity:\n  error:\n    - TODO\n---\nignore:\n  - NOTE\n"),
				},
			},
		}
		_, err := LoadRemote(fetcher, "owner/repo", "")
		if err == nil {
			t.Fatal("LoadRemote() expected error for multiple YAML documents, got nil")
		}
		wantSource := "owner/repo:main:.github/gh-pr-todo.yml"
		if got := err.Error(); !strings.Contains(got, wantSource) || !strings.Contains(got, "multiple YAML documents") {
			t.Fatalf("LoadRemote() error = %q, want source %q and multiple-document cause", got, wantSource)
		}
	})

	t.Run("missing default refs skips scope", func(t *testing.T) {
		fetcher := &fakeFetcher{
			refs: RemoteConfigRefs{
				// Only head refs, no default
				HeadRefOid: "abc123",
				HeadRepo:   "forkuser/repo",
			},
			fileContents: map[string]map[string][]byte{
				"forkuser/repo:abc123": {
					".github/gh-pr-todo.yml": []byte("severity:\n  error:\n    - TODO\n"),
				},
			},
		}
		cfg, err := LoadRemote(fetcher, "owner/repo", "42")
		if err != nil {
			t.Fatalf("LoadRemote() unexpected error: %v", err)
		}
		if cfg.Severities["TODO"] != todotype.SeverityError {
			t.Fatalf("expected TODO=error, got %v", cfg.Severities)
		}
	})
}
