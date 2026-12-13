# Repository layout and stack

Where things live, what they are built with, and the published images. It appends to the root `CLAUDE.md` and never overrides it.

## Contributor documentation

Contributor-facing documentation lives outside this file, because it is written
for people who have not read this one: `README.md` (features, install,
self-hosting), `CONTRIBUTING.md` (setup, review conventions), `SECURITY.md`
(disclosure, what a self-hoster owns, accepted risks), `CODE_OF_CONDUCT.md`,
`CHANGELOG.md`, and `docs/README.md` as the documentation index. Keep them in
step with this file when a convention changes.

## Repository Structure

Layer directories hold one file per domain, named after it (`league.go`,
`leagues.ts`), so the file you want is usually the domain name. Counts below
are orientation, not inventory — don't update them for a single new file.

```
backend/              Go API server
  cmd/api/            Entrypoint (main.go)
  internal/
    api/
      handler/        HTTP handlers, ~45 domains
      middleware/     auth.go (JWT → context), logger.go, ratelimit.go
      router.go       Chi route definitions — the one map of the whole API
    config/           Env-based config (envconfig struct tags) + Validate()
    db/
      db.go           pgxpool connection
      migrate.go      Embedded golang-migrate runner
      migrations/     Sequential SQL migrations (head: `ls` and look at the tail)
      redis.go        Redis client setup
      seed/           Dev seed data (seed.sql + seed.go)
    email/            Email template renderer (renderer.go)
    model/            Domain types, ~36 files. Also holds the pure rules worth
                      unit-testing without a DB (moderator.go, notification.go)
    repository/       Data access layer (pgx queries), ~40 domains
    service/          Business logic layer, ~44 domains
frontend/             React SPA
  src/
    api/              API client modules (typed fetch wrappers per domain)
      client.ts       Base fetch client with Bearer token injection
    catalog/          Static data catalogs (pelletCatalog.ts, rifleCatalog.ts)
    components/       Shared UI components, plus per-feature subfolders
                      (dashboard/, leagues/, wizard/, pelletWizard/, eventWizard/)
    config/           App configuration (targetPresets.ts)
    hooks/            usePullToRefresh, useSmartBack, autosave/measurement hooks
    offline/          scoreOutbox.ts — queued score submissions
    pages/            Route page components, ~88 pages
    store/            Zustand stores (auth, theme, toast, navigation, nativeToken)
    utils/            Ballistics, hole detection, dates, share, push, routing rules
    routeTree.tsx     TanStack Router route tree (rootRoute/authRoute/appRoute)
    router.ts         Router instance
e2e/                  Playwright suite (see E2E_TESTING.md)
docs/                 Long-form design notes
landing/              Static landing page (index.html, robots.txt, sitemap.xml)
brand/                SVG brand assets
scripts/              build-mobile + e2e helpers (.sh and .ps1)
```

`__tests__/` folders sit next to the code they cover (`api/`, `pages/`,
`components/`, `hooks/`, `store/`, `utils/`).

Root also carries the public-project files: `LICENSE` (AGPL-3.0), `README.md`,
`CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, `CHANGELOG.md` and
`.editorconfig`, plus `.github/` issue and pull-request templates and
`dependabot.yml`. `.jules/` holds the engineering journals — recurring bug and
vulnerability patterns found in this codebase. Keep one such directory: a second one whose name
differs only by case (`.Jules/`) cannot be checked out on a case-insensitive
filesystem (macOS and Windows by default) and leaves a contributor with a
permanently dirty working tree.

The Go module is `github.com/jnnngs/sub-12/backend`, which no longer matches the
repository at `github.com/eyupio/sub12`. That is a known cosmetic inconsistency,
left alone deliberately: the module is an application rather than a library, so
nothing ever `go get`s that path, and renaming it rewrites the import line of
~157 files for no functional gain. If it is ever renamed, do it as its own commit
and nothing else.

## Tech Stack

- **Backend:** Go 1.26, Chi v5 router, pgx v5, zerolog, envconfig, golang-jwt v5, go-redis v9
- **Database:** PostgreSQL 16, Redis 7
- **Frontend:** React 19, TypeScript 6, Vite 8, TanStack Router + Query, Zustand 5, Tailwind CSS v3, Recharts 3, Lucide React icons
- **Mobile:** Capacitor 6 (PWA-first, via vite-plugin-pwa)
- **Also in the backend:** `fogleman/gg` + `golang.org/x/image` render the `/og/*.png` share cards, `pquerna/otp` backs two-factor auth, `minio-go` ships encrypted database backups to S3-compatible storage, `alicebob/miniredis` fakes Redis in tests
- **Testing:** Go test + testify (backend), Vitest + Testing Library (frontend), Playwright (e2e)
- **CI/CD:** GitHub Actions → GHCR container images (see `docs/claude/ci-pipeline.md`)
- **Migrations:** golang-migrate with embedded SQL files (pgx5 driver)

## Container Images

- `ghcr.io/eyupio/sub-12-backend:latest`
- `ghcr.io/eyupio/sub-12-frontend:latest`
- `release.yml` publishes to `ghcr.io/${{ github.repository_owner }}/sub-12-*`, so
  a fork's own builds land under its own owner. Set `IMAGE_REPO` in `.env` to run
  them instead of ours
- Tag with `IMAGE_TAG` env var in `docker-compose.yml` for pinned deploys
- Production frontend nginx proxies `/api/` to backend container (no host port exposed for backend)
