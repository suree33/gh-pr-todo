# AGENTS.md

## Architecture

This is a GitHub CLI extension (`gh pr-todo`) that extracts TODO/FIXME/HACK/NOTE/XXX/BUG comments from PR diffs.

- `main.go` / `cli.go` — thin CLI entrypoint and composition root; uses `pflag` for flags and injects output/error writers.
- `internal/scan/` — use-case orchestration across source, diff, detect, and report boundaries.
- `internal/github/client.go` — GitHub source client; creates revision-pinned scan snapshots and fetches PR diffs and file contents via `go-gh/v2` with injectable dependencies.
- `internal/diff/` — unified-diff state machine producing added line ranges and contents.
- `internal/detect/` — TODO extraction; uses Tree-sitter for syntax-aware detection in supported languages, with regex fallback for others.
- `internal/output/` — terminal, JSON, and GitHub Actions output to an `io.Writer`.
- `internal/config/`, `internal/policyresolve/` — load `.gh-pr-todo.yml` and user config, and pick the config source for a run.
- `internal/todotype/`, `internal/pathfilter/` — type severity, ignore, and path-exclusion policy applied to findings.
- `internal/initcmd/` — `gh pr-todo init`.
- `pkg/types/` — shared `TODO` type.

## Build / Lint / Test

- Build: `go build -v ./...`
- Run: `go run .` (or `go run . --help` to show usage)
- Lint: `golangci-lint run`
- Test: `go test -v ./...` (single: `go test -v -run TestName ./<pkg>`)

## Code Style

- Errors: print to stderr and return early.
- No comments unless explaining non-obvious logic.
- Tests: table-driven with `t.Run`.

## Commits / PR Style

- Use the `contextual-commit` skill when creating commits.
- Prefer writing commits and pull requests in English.
- Use `!` only for intentional breaking changes.
