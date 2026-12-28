# Handoff — CI completion-time improvements

## Objective

Shorten the pull request CI gate on `eyupio/sub12` without skipping checks, weakening assertions, or bypassing branch protection.

## Current phase

PR #686 merged. Follow-up handoff-only PR open to record the merge outcome.

## Current PR

- Branch: `reet/handoff-686`
- Purpose: record PR #686's merge outcome in the handoff; no code or CI changes.
- Status: open until merged.

## Merged work: PR #686

- Branch: `reet/sub12-c2b7c484c4600227bb11e21463cae801` (deleted on merge)
- PR: #686 — https://github.com/eyupio/sub12/pull/686
- Merge commit: `5b285ef24f0200b02305315fa602264ec28e9b6c` (squash merge onto `main`)
- Merged at: 2026-12-28T09:16:07Z

## Completed in PR #686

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
  - Run for `449fb43`: Plan, Backend (Go), Frontend (React), Docker image smoke tests, Build APK, Build IPA, CodeQL and all Analyze jobs passed.
  - Cold-cache timings on that run: Backend 9m29s (Vet 218s + Test 85s + non-race Build 160s), Frontend 4m00s, Docker 6m37s (backend image cold 351s, frontend cached 5s), Build APK 9m14s, Build IPA 52s. These were cold because `main` had not yet written the Go/Gradle/Docker caches and the Zoomies queue added 3–10 minutes of waiting per job. Warm-cache numbers will be measured on subsequent PRs now that `main` runs the save steps.
- Codex review finding on `android.yml` (`cache-write-only` left main builds cold) was addressed in `523d807` by removing the input and relying on the action's branch-aware default; replied on the PR.
- No required status checks are configured in the `Protect Main` ruleset; all reported checks passed before merging.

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

1. Merge this handoff-only follow-up PR once its checks pass.
2. Confirm the `main` push after #686 saves the Go, Gradle and scoped Docker caches, then re-measure with `python3 ci-timings.py --repo eyupio/sub12 --heads 20 --event pull_request --save after.json` once 10+ PRs have run.
3. If warm-cache Backend time is still too long, consider whether the non-race `go build` should reuse the race cache or move off the critical path; the cold run spent 160s there.
4. No separate project plan file exists in the repository; no further planned work item is defined beyond this work and the open Dependabot PRs (#680–#685), which were not modified.

## Merge outcome

- PR #686 merged as squash commit `5b285ef24f0200b02305315fa602264ec28e9b6c` on 2026-12-28.
