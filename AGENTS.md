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

## Commits / PR Style

- Use the `contextual-commit` skill when creating commits.
- Prefer writing commits and pull requests in English.
- When creating a PR, always fill out the PR body using `.github/PULL_REQUEST_TEMPLATE.md` as the template.
- When a PR resolves a GitHub issue, start the PR body with `Closes #123` (using the real issue number), before the template sections, so merging the PR closes the source issue automatically.
- Squash-merge commit messages feed release-please, so write every PR title as a Conventional Commit: `type: description` or `type(scope): description`. Do not use custom prefixes such as `SWF(...)`.
- Choose the conventional type that matches the change and its release impact: use `feat` for user-facing functionality, `fix` for bug fixes, `perf` for performance improvements, `refactor` for behavior-preserving restructuring, and `chore`/`ci`/`build` for maintenance. Use `!` or `BREAKING CHANGE` only when the PR intentionally breaks supported behavior; do not mark a bug fix as breaking only because invalid input that was previously accepted now fails.
- If a PR is merged with the wrong title, edit the merged PR body to add a `BEGIN_COMMIT_OVERRIDE` / `END_COMMIT_OVERRIDE` block with the correct commit message, then rerun release-please:

  ```text
  BEGIN_COMMIT_OVERRIDE
  fix(config): reject unknown top-level keys
  END_COMMIT_OVERRIDE
  ```
