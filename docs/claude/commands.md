# Build, run and install commands

The full command reference and the installer's invariants. The root `CLAUDE.md` lists the everyday checks; it appends to that file and never overrides it. Migration commands are in `backend/internal/db/migrations/CLAUDE.md`.

## Build & Run Commands

### Development

```bash
# Start infra (postgres + redis) via top-level Makefile
make dev                        # docker compose -f docker-compose.dev.yml up -d

# Backend
cd backend && make run          # starts API on :8080
cd backend && make test         # go test -race -count=1 ./...
                                # database-backed tests skip unless DB_HOST is set
cd backend && make lint         # go vet ./...
cd backend && make build        # compiles to bin/api
cd backend && make tidy         # go mod tidy + verify
cd backend && make seed         # load dev seed data (admin accounts, password: password123)

# Frontend
cd frontend && npm run dev      # Vite dev server on :5173
cd frontend && npm run check    # TypeScript type check (tsc -b — see below)
cd frontend && npm run lint     # ESLint
cd frontend && npm test         # Vitest (vitest run)
cd frontend && npm run build    # Production build (tsc -b && vite build)

# Mobile (Capacitor) — wraps the dist/ bundle as native Android/iOS apps.
# Native apps target https://sub12.io/api/v1 (relative /api won't resolve in a
# WebView); see frontend/README.md for prerequisites and the full workflow.
cd frontend && npm run build:mobile   # tsc -b && vite build && cap sync
cd frontend && npm run run:android    # build + launch on emulator/device
cd frontend && npm run run:ios         # macOS + Xcode only

# End-to-end (Playwright) — drives a real browser against a real stack.
./scripts/e2e.sh                # or scripts/e2e.ps1 on Windows; see E2E_TESTING.md
cd e2e && npm test              # once a stack is already up
```

The e2e suite is **not** in the PR gate (`e2e.yml` is manual only), so run it
yourself when changing a flow it covers — score capture, leagues, events, clubs.

`npm run check` is `tsc -b`, not `tsc --noEmit`. The root `tsconfig.json` is a
solution file — `"files": []` plus references to `tsconfig.app.json` and
`tsconfig.node.json` — so a plain `tsc --noEmit` resolves *no* input files and
exits 0 on any codebase, however broken. Only build mode follows the references.

Both `frontend/android/` and `frontend/ios/` are committed (the iOS project was generated with
`npx cap add ios` on a Mac — it can't be created on Linux). The web assets
`cap sync` copies into the native projects are git-ignored (regenerated from
`dist/`). CI builds both: `android.yml` on a Linux runner, `ios.yml` on a
Blacksmith macOS runner.

### Production

```bash
docker compose up -d            # pulls GHCR images: postgres, redis, backend, frontend
docker compose logs backend     # check for migration/startup errors
```

### Top-Level Makefile

```bash
make install   # interactive installer (scripts/install.sh)
make dev       # start infra (postgres + redis) for local dev
make up        # start full stack (infra + backend + frontend containers)
make down      # stop all containers
make logs      # tail all container logs
make build     # build backend binary + frontend bundle
make check     # everything the PR gate runs, both halves
make security  # govulncheck + npm audit, mirroring security.yml
make help      # list targets
```

`scripts/install.sh` is the front door for anyone who did not write this code:
it checks prerequisites, generates real secrets, writes `.env` at mode 600,
prepares `data/backups` with the UID the container needs, runs migrations and
waits for a healthy stack. Three modes — `dev`, `self-host`, `build` — plus
`--check`, `--yes` and `--no-start` for unattended use.

Two invariants it maintains, both of which bite if you edit it:

- **It never rotates a secret already in `.env`.** Rotating `JWT_SECRET` signs
  every user out; rotating `DB_PASSWORD` after Postgres has initialised locks the
  app out of its own database, because Postgres keeps the password it was created
  with and ignores the variable afterwards. `secret_for()` reuses any existing
  non-placeholder value, and `check_postgres_password_matches()` catches the
  leftover-data-directory case before it becomes a confusing migration failure.
- **`is_placeholder()` mirrors `isPlaceholderSecret()` in
  `internal/config/config.go`.** If the two drift, the installer writes a config
  the backend then refuses to boot. Change both together.
