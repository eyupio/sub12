# CLAUDE.md — sub-12 Project Instructions

## Project Overview

sub-12 is a target shooting companion app (PWA + Capacitor) for logging 25-shot score cards, managing gear (rifles & pellets), running leagues and events, pellet testing with image-based measurement, clubs, achievements, and social features (follows, activity feed, posts, comments). Monorepo with `backend/` (Go) and `frontend/` (React/TypeScript).

`AGENTS.md` is a pointer to this file — this is the single source of truth, so
document a change here (or in the `docs/claude/` file it points to) and nowhere else.

**sub12 is public and AGPL-3.0 licensed.** Two consequences that change how you
work on it:

- Every placeholder in `.env.example` is now public knowledge, so
  `config.Validate()` refuses to boot production with one. See "Placeholder
  credentials are refused" in `docs/claude/environment.md` — that section is the
  most security-relevant rule in this repository.
- AGPL section 13 obliges a modified copy run as a network service to offer its
  source to the people using it. The **Source** link in `Layout.tsx`'s footer,
  built from `sourceUrl()` in `utils/site.ts`, is how we discharge that. It is a
  licence obligation, not decoration — don't remove it, and a fork sets
  `VITE_SOURCE_URL` rather than deleting it.

## Everyday commands

```bash
make dev                                # postgres + redis for local development
make check                              # everything the PR gate runs, both halves
cd backend && make test && make lint    # DB-backed tests skip unless DB_HOST is set
cd frontend && npm run check && npm run lint && npm test
```

`npm run check` is `tsc -b`; a plain `tsc --noEmit` checks nothing here. The e2e
suite is not in the PR gate: run `./scripts/e2e.sh` yourself when changing score
capture, leagues, events or clubs. The full list is in `docs/claude/commands.md`.

## Rules for every change

- **Schema changes:** always `make migrate-create`, idempotent DDL, never reuse a
  number, one concern per migration, a `.down.sql` that fully reverses it. The
  full rules are in `backend/internal/db/migrations/CLAUDE.md`.
- **Placeholder credentials are refused:** in production `config.Validate()`
  refuses any value from `.env.example` (they are public), a short
  `JWT_SECRET`, a wildcard or localhost `CORS_ORIGIN` and an unencrypted
  database without `DB_ALLOW_INSECURE_LOCAL_NETWORK`. A new placeholder goes in
  `placeholderSecrets` and in `is_placeholder()` in `scripts/install.sh` together.
- **Outgoing public URLs:** a link sent by email or push is built from a config
  field derived from `SITE_URL`, never a hard-coded host or a localhost default.
- **Layers:** Handler → Service → Repository in the backend; parameterised pgx
  queries only; `zerolog` for logging.

## General

- Don't add features, refactoring, or improvements beyond what is asked
- Don't add comments or docstrings to code you didn't change
- Don't create wrapper functions for one-time operations
- Prefer editing existing files over creating new ones

## Subsystem rules

The long rules live in `docs/claude/`, one file per area, so this file stays an index plus the rules that apply to every change. Read the file for the area you are working in before you change it.

| Section name | File | Read it when |
| --- | --- | --- |
| Share URLs and slugs; A card's context is never final; Naming a picked location; Seasons and rounds are maintained, not just created; Moderator roles; Notifications; Announcements; A deployment owns its own identity; Indexable surface (sitemap, robots.txt, canonicals) | `docs/claude/domain-rules.md` | changing leagues, clubs, events, score cards, notifications, setup or anything a crawler sees |
| Public (no auth); Protected; Admin | `docs/claude/api-routes.md` | adding or changing a route |
| Demo Recordings & Video Guides | `docs/claude/demo-recordings.md` | recording or registering a video |
| Simulation Realism | `docs/claude/simulation-realism.md` | touching the activity simulation |
| Environment Variables | `docs/claude/environment.md` | adding or changing configuration |
| CI Pipeline; Security scanning; CI workflows are a security surface | `docs/claude/ci-pipeline.md` | touching a workflow, `make security` or a vulnerability finding |
| Frontend Design System | `docs/claude/frontend-design-system.md` | styling, motion, overlays or loading states |
| Outgoing public URLs; Placeholder credentials are refused | `docs/claude/environment.md` | adding a config field, a user-facing link or a secret |
| Database Migrations; Critical Migration Rules | `backend/internal/db/migrations/CLAUDE.md` | any schema change |
| Backend (Go) | `backend/CLAUDE.md` | writing Go in `backend/` |
| Frontend (TypeScript/React) | `frontend/CLAUDE.md` | writing code in `frontend/`, adding a page or route |
| API Structure | `docs/claude/api-routes.md` | changing a route or a root path a crawler hits |
| Build & Run Commands; Top-Level Makefile; installer invariants | `docs/claude/commands.md` | running, building, mobile, e2e, editing `scripts/install.sh` |
| Repository Structure; Tech Stack; Container Images | `docs/claude/repository.md` | finding where code lives, the stack, or the published images |
