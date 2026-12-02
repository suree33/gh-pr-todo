# AGENTS.md

## Architecture

This is a GitHub CLI extension (`gh pr-todo`) that extracts TODO/FIXME/HACK/NOTE/XXX/BUG comments from PR diffs.

- `main.go` / `cli.go` — thin CLI entrypoint and composition root; uses `pflag` for flags and injects output/error writers.
- `internal/scan/` — use-case orchestration across source, diff, detect, and report boundaries.
- `internal/github/client.go` — GitHub source client; creates revision-pinned scan snapshots and fetches PR diffs and file contents via `go-gh/v2` with injectable dependencies.
- `internal/diff/` — unified-diff state machine producing added line ranges and contents.
- `internal/detect/` — TODO extraction; uses Tree-sitter for syntax-aware detection in supported languages, with regex fallback for others.
- `internal/output/printer.go` — Terminal output rendering (colored, grouped display) to an `io.Writer`.
- `pkg/types/` — shared `TODO` type.

## Build / Lint / Test

- Build: `go build -v ./...`
- Run `main.go`: `go run .` (or `go run . --help` to show usage)
- Lint: `golangci-lint run` (config: `.golangci.toml`, golangci-lint v2, formatters: gofmt)
- Test all: `go test -v ./...`
- Test single: `go test -v -run TestName ./internal/...` (`internal/` and `internal/github/` have tests)

## Code Style

- Go: use stdlib over third-party helpers.
- Imports: stdlib block, then third-party, separated by blank line.
- Formatting: `gofmt`. No comments unless explaining non-obvious logic.
- Error handling: print to stderr and return early; no `log.Fatal` or panics.
- Tests: table-driven with `t.Run`, use `reflect.DeepEqual` for struct comparison.
- Naming: exported types in `pkg/types/`, unexported helpers in `internal/`.

## Parallel PR Integration

- Before parallel PRs that touch the same layer or overlapping files are started, the person or session coordinating the work writes the planned merge order and names one integration owner for the group in each ticket or task prompt. Do not start overlapping PRs in parallel while either is undecided.
- The integration owner resolves cross-PR conflicts, coordinates retargeting, and decides when CI and QA must be rerun. Other PR owners report blockers to the integration owner and do not change the shared overlap independently.
- When dependent work must start before its base PR merges, open it as a stacked PR based on the base PR's branch. Otherwise, wait for the base PR to merge before starting the dependent work.
- When a stacked base branch changes, merge the base branch into the dependent PR branch. When a stacked base PR merges, retarget the dependent PR to `main`, merge `origin/main` into it, resolve conflicts, and rerun CI and any required QA before treating prior evidence as valid.
- Bring `main` into a PR branch with a merge commit (`git merge origin/main`). Do not rebase or force-push unless the integration owner explicitly requests it.
- Any merge of `main`, retarget, or conflict resolution that changes the PR head invalidates CI and QA evidence from the old head. Rerun the relevant checks against the new head and report the head SHA.

## Commits / PR Style

- Use the `contextual-commit` skill when creating commits.
- Prefer writing commits and pull requests in English.
- When creating a PR, always fill out the PR body using `.github/PULL_REQUEST_TEMPLATE.md` as the template.
