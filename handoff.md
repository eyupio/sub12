# Handoff — CI completion-time improvements

## Objective

Shorten the pull request CI gate on `eyupio/sub12` without skipping checks, weakening assertions, or bypassing branch protection.

## Current phase

PR open: changes implemented and locally validated, awaiting CI, review and merge.

## Current PR

- Branch: `reet/sub12-c2b7c484c4600227bb11e21463cae801`
- PR: #686 — https://github.com/eyupio/sub12/pull/686
- Purpose: parallelise and scope the CI gate, remove duplicate/cold work, and align caches.
- Status: open, awaiting CI, review and merge.

## Completed in this PR

- Removed the false `docker` dependency on backend/frontend so image smoke builds run alongside tests.
- Added `scripts/ci-scope.sh` + `scripts/ci-scope.test.sh` and a hosted `plan` job so PRs run only affected jobs; unknown paths and `main` run everything. Cross-reads mapped: `frontend/nginx.conf`, `frontend/public/robots.txt` trigger backend; test-only changes skip image builds.
- Backend: `go vet -race` shares the race build cache with `go test -race -vet=off`; added a separate Go build-cache restore/save (written only on `main`); coverage produced only on `main`.
- Frontend: coverage produced only on `main`.
- Docker: PRs read Release-owned BuildKit cache scopes read-only (no per-PR cache writes), no `load: true`; `main` skips the duplicate smoke job because Release builds the same images.
- Release: cache scopes aligned to `backend`/`frontend`; concurrency queues instead of cancelling in-flight publishes.
- Android: `gradle/actions/setup-gradle` cache (read-only on PRs, restored and written on `main`) and `--build-cache`.
- Concurrency on `ci.yml`, `android.yml`, `ios.yml`, `release.yml`, `security.yml` no longer cancels default-branch runs.
- Backend DB tests migrate once per process (`testPool` `sync.Once`) instead of once per test.
- Updated `docs/claude/ci-pipeline.md`.

## Validation

- `bash scripts/ci-scope.test.sh` — passes (all scope cases incl. moved file, unknown path, non-merge commit, default branch, handoff).
- `actionlint` — no errors; only expected custom runner-label warnings (`zoomies-linux-x64`, `blacksmith-12vcpu-macos-15`, new `ubuntu-slim` unknown to the local actionlint version).
- Go, PostgreSQL and Docker are unavailable in this environment, so backend/frontend/Docker suites were not run locally; CI confirmed them:
  - Run for `523d807`: Plan, Backend (Go), Frontend (React), Docker image smoke tests, Build APK, Build IPA, CodeQL and all Analyze jobs passed.
  - First-run cold-cache timings on that run: Backend 9m55s (Vet 230s + Test 75s), Frontend 4m32s, Docker 5m36s (backend image cold 299s, frontend cached 5s), Build APK 7m21s, Build IPA 54s. Warm-cache numbers will be measured on subsequent PRs after `main` writes the Go/Gradle/Docker caches.
- Codex review finding on `android.yml` (`cache-write-only` left main builds cold) was addressed in `523d807` by removing the input and relying on the action's branch-aware default; replied on the PR.

## Measured baseline (before)

From 20 finished pull request commits (`ci-timings.py --event pull_request`):

- End to end: 15m16s median / 25m11s p90.
- Longest chain waiting: 0m46s / 5m26s; running: 14m02s / 17m28s.
- Longest chain: `Backend (Go)` (8m45s) → `Docker image smoke tests` (5m00s).
- Main pushes: 27m48s median / 50m50s p90 (waiting 10m40s / 16m58s).

## Decisions and context

- `plan` runs on GitHub-hosted `ubuntu-slim` so the few-second path map does not queue on Zoomies; if hosted runners are blocked by org policy, move it back to `zoomies-linux-x64`.
- The repository Actions cache is at its ~10 GB limit, mostly CodeQL Java dependency caches (~5 GB) and BuildKit blobs; setup-go's own cache was absent/evicted, hence the dedicated Go build-cache key. PR Docker cache writes were removed to stop churning that limit.
- `gradle/actions/setup-gradle` uses its default enhanced provider, free for public repositories; switch to `cache-provider: basic` if a fully open-source provider is preferred.
- No required status checks exist in the `Protect Main` ruleset (only deletion / non-fast-forward rules); job names `Backend (Go)`, `Frontend (React)` and `Docker image smoke tests` are unchanged.

## Known issues / risks / blockers

- Pre-existing, not changed: a manual re-run of an older Release run can still overwrite `latest`; no live-image revision guard is implemented.
- `Security` workflow is manually disabled in repository settings; `ci.yml` keeps its advisory govulncheck and npm audit steps.
- Hosted runner availability for `Plan` must be confirmed by this PR's own run.

## Next steps

1. Confirm CI checks pass on this PR (including `Plan`, scoped jobs, Android Gradle cache restore and Docker cache reads). Fix any failures and push.
2. Address review comments and resolve conflicts if any.
3. Merge when green; record the PR number and merge commit in a follow-up handoff update.
4. After merge, re-measure with `python3 ci-timings.py --repo eyupio/sub12 --heads 20 --event pull_request --save after.json` once 10+ PRs have run.
5. No separate project plan file exists in the repository; no further planned work item is defined beyond this PR and the open Dependabot PRs (#680–#685).

## Merge outcome

- Not yet merged.
