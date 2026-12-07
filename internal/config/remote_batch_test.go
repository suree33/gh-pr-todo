package config

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/Suree33/gh-pr-todo/internal/todotype"
)

// batchFetcher answers batch lookups from the same file map its embedded
// fakeFetcher serves one file at a time. Files listed in unknown are left for
// FetchFileAtRef, as a real batch does for results it cannot vouch for.
type batchFetcher struct {
	*fakeFetcher
	unknown  map[string]bool // repo+":"+ref+":"+path
	noAnswer bool
	batches  [][]RemoteFile
}

func (b *batchFetcher) LookupFilesAtRefs(files []RemoteFile) []RemoteFileLookup {
	b.batches = append(b.batches, append([]RemoteFile(nil), files...))
	if b.noAnswer {
		return nil
	}
	lookups := make([]RemoteFileLookup, len(files))
	for i, file := range files {
		key := file.Repo + ":" + file.Ref
		if b.unknown[key+":"+file.Path] {
			continue
		}
		if data, ok := b.fileContents[key][file.Path]; ok {
			lookups[i] = RemoteFileLookup{State: RemoteLookupFound, Data: data}
		} else {
			lookups[i] = RemoteFileLookup{State: RemoteLookupMissing}
		}
	}
	return lookups
}

type loadOutcome struct {
	cfg Config
	err string
}

func loadOutcomeOf(fetcher RemoteConfigFetcher, opts RemoteOptions) loadOutcome {
	cfg, err := LoadRemote(fetcher, opts)
	if err != nil {
		return loadOutcome{cfg: cfg, err: err.Error()}
	}
	return loadOutcome{cfg: cfg}
}

// TestLoadRemoteBatchMatchesPerFileLookups checks that batching changes only
// how files are fetched: for every combination of present, absent, and
// invalid config files across head, base, and default revisions, the batched
// load returns the same config or error as fetching each file on its own.
func TestLoadRemoteBatchMatchesPerFileLookups(t *testing.T) {
	t.Parallel()
	base := RemoteConfigRefs{
		HeadRepo: "fork/repo", HeadRefOid: "head1",
		BaseRepo: "owner/repo", BaseBranchRef: "release", BaseRefOid: "base1",
		DefaultRepo: "owner/repo", DefaultBranchRef: "main",
	}
	slots := []struct{ key, path string }{
		{"fork/repo:head1", ".github/gh-pr-todo.yml"},
		{"fork/repo:head1", ".gh-pr-todo.yml"},
		{"owner/repo:base1", ".github/gh-pr-todo.yml"},
		{"owner/repo:base1", ".gh-pr-todo.yml"},
		{"owner/repo:main", ".github/gh-pr-todo.yml"},
		{"owner/repo:main", ".gh-pr-todo.yml"},
	}
	// Each valid file ignores a distinct path, so the loaded config shows
	// which file won; invalid files fail with an error naming their source.
	contents := func(slot, choice int) []byte {
		if choice == 1 {
			return []byte(fmt.Sprintf("ignore_paths:\n  - slot%d/**\n", slot))
		}
		return []byte("severity:\n  critical:\n    - TODO\n")
	}

	runs := 0
	for combo := 0; combo < 729; combo++ {
		files := make(map[string]map[string][]byte)
		n := combo
		for i, slot := range slots {
			choice := n % 3
			n /= 3
			if choice == 0 {
				continue
			}
			if files[slot.key] == nil {
				files[slot.key] = make(map[string][]byte)
			}
			files[slot.key][slot.path] = contents(i, choice)
		}
		for _, opts := range []RemoteOptions{{}, {UseHeadConfig: true}} {
			want := loadOutcomeOf(&fakeFetcher{refs: base, fileContents: files}, opts)

			batch := &batchFetcher{fakeFetcher: &fakeFetcher{refs: base, fileContents: files}}
			if got := loadOutcomeOf(batch, opts); !reflect.DeepEqual(got, want) {
				t.Fatalf("combo %d %+v: batched = %+v, per-file = %+v", combo, opts, got, want)
			}
			if len(batch.fileCalls) != 0 {
				t.Fatalf("combo %d %+v: batched load fetched files one at a time: %v", combo, opts, batch.fileCalls)
			}
			if len(batch.batches) != 1 {
				t.Fatalf("combo %d %+v: batch lookups = %d, want 1", combo, opts, len(batch.batches))
			}
			runs++
		}
	}
	if runs != 1458 {
		t.Fatalf("compared %d loads, want 1458", runs)
	}
}

func TestLoadRemoteBatchLookupsInPrecedenceOrder(t *testing.T) {
	t.Parallel()
	refs := RemoteConfigRefs{
		HeadRepo: "fork/repo", HeadRefOid: "head1",
		BaseRepo: "owner/repo", BaseBranchRef: "main", BaseRefOid: "base1",
		DefaultRepo: "owner/repo", DefaultBranchRef: "main",
	}
	batch := &batchFetcher{fakeFetcher: &fakeFetcher{refs: refs}}
	if _, err := LoadRemote(batch, RemoteOptions{UseHeadConfig: true}); err != nil {
		t.Fatalf("LoadRemote() unexpected error: %v", err)
	}
	want := [][]RemoteFile{{
		{Repo: "fork/repo", Ref: "head1", Path: ".github/gh-pr-todo.yml"},
		{Repo: "fork/repo", Ref: "head1", Path: ".gh-pr-todo.yml"},
		{Repo: "owner/repo", Ref: "base1", Path: ".github/gh-pr-todo.yml"},
		{Repo: "owner/repo", Ref: "base1", Path: ".gh-pr-todo.yml"},
	}}
	if !reflect.DeepEqual(batch.batches, want) {
		t.Fatalf("batch lookups = %v, want %v", batch.batches, want)
	}
}

func TestLoadRemoteBatchUnknownFilesUseFetchFileAtRef(t *testing.T) {
	t.Parallel()
	refs := RemoteConfigRefs{BaseRepo: "owner/repo", BaseBranchRef: "release", BaseRefOid: "base1", DefaultRepo: "owner/repo", DefaultBranchRef: "main"}
	files := map[string]map[string][]byte{
		"owner/repo:main": {".gh-pr-todo.yml": []byte("severity:\n  warning:\n    - TODO\n")},
	}

	t.Run("unknown entries are fetched individually in order", func(t *testing.T) {
		batch := &batchFetcher{
			fakeFetcher: &fakeFetcher{refs: refs, fileContents: files},
			unknown: map[string]bool{
				"owner/repo:base1:.gh-pr-todo.yml": true,
				"owner/repo:main:.gh-pr-todo.yml":  true,
			},
		}
		cfg, err := LoadRemote(batch, RemoteOptions{})
		if err != nil {
			t.Fatalf("LoadRemote() unexpected error: %v", err)
		}
		if !cfg.Found || cfg.Severities["TODO"] != todotype.SeverityWarning {
			t.Fatalf("LoadRemote() = %+v, want config from owner/repo:main:.gh-pr-todo.yml", cfg)
		}
		wantCalls := []string{"owner/repo:base1:.gh-pr-todo.yml", "owner/repo:main:.gh-pr-todo.yml"}
		if !reflect.DeepEqual(batch.fileCalls, wantCalls) {
			t.Fatalf("individual fetches = %v, want %v", batch.fileCalls, wantCalls)
		}
	})

	t.Run("missing batch answers fall back to individual fetches", func(t *testing.T) {
		batch := &batchFetcher{fakeFetcher: &fakeFetcher{refs: refs, fileContents: files}, noAnswer: true}
		want := loadOutcomeOf(&fakeFetcher{refs: refs, fileContents: files}, RemoteOptions{})
		if got := loadOutcomeOf(batch, RemoteOptions{}); !reflect.DeepEqual(got, want) {
			t.Fatalf("LoadRemote() = %+v, want %+v", got, want)
		}
		if len(batch.fileCalls) != 4 {
			t.Fatalf("individual fetches = %v, want all 4 candidates", batch.fileCalls)
		}
	})

	t.Run("individual fetch errors keep their scope context", func(t *testing.T) {
		batch := &batchFetcher{
			fakeFetcher: &fakeFetcher{refs: refs, fetchFileError: errors.New("HTTP 500")},
			unknown:     map[string]bool{"owner/repo:main:.github/gh-pr-todo.yml": true},
		}
		_, err := LoadRemote(batch, RemoteOptions{})
		want := "fetching .github/gh-pr-todo.yml from owner/repo at main (default): HTTP 500"
		if err == nil || err.Error() != want {
			t.Fatalf("LoadRemote() error = %v, want %q", err, want)
		}
	})
}
