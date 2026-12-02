---
name: ci-green
description: Use when checking, rerunning, or reporting GitHub Actions CI status for a pull request in this repository, especially before calling CI green.
---

# CI Green

Use this rule before saying CI is green, treating CI as mergeable, or deciding whether to rerun jobs.

## Green means the final head

1. Identify the PR's current head SHA after the latest push, rebase, or conflict resolution.
2. List the target branch's required status checks from branch protection. In Devin sessions, use `git_branch_protection`.
3. Inspect those required checks on the exact head SHA. In Devin sessions, use `git_pr_checks` or `git_commit_checks`; outside Devin, use the GitHub UI or API. Completion alone is not enough.
4. Say CI is green only when every required check on the final head has conclusion `success`.

Never infer green from a successful older run, a green non-required check, or a run whose remaining jobs were cancelled.

## Cancelled and failed jobs

- Treat `cancelled` as a failure for this rule. It is not success. If the cancelled run is for an older superseded SHA, ignore that run only because the SHA is old; the final head still needs successful required checks.
- For an external failure, such as a runner, network, API, rate-limit, or artifact-timing failure rather than a code failure, rerun only failed jobs.
- Use `gh run rerun <run-id> --failed` to rerun every failed job in a run, or `gh run rerun --job <job-database-id>` for one job. Get job database IDs with `gh run view <run-id> --json jobs --jq '.jobs[] | {name, databaseId}'`.
- Do not rerun the whole workflow by default.

## Release assets

- If a job fails because a release asset for the extension is not published yet, do not report green or treat it as a code failure. Wait until the expected asset exists on the GitHub release, then rerun only the failed jobs.
- Check asset presence explicitly, for example with `gh release view <tag> --json assets`. Release creation does not mean asset publication has finished; `publish-assets` runs after release creation.

## macOS jobs

macOS runner jobs were removed and are out of scope. Do not wait for macOS checks, recreate macOS jobs, or treat their absence as a failure. Darwin binaries are still built as parallel steps in the Ubuntu `Build` job.

## Reporting

When CI is not green, report the exact blocking required checks, their conclusions, and the head SHA. Never say CI is green while waiting for reruns or release asset publication.
