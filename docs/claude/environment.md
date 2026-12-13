# Environment variables

The required and optional environment variables, with defaults, and the two production guards on them: "Outgoing public URLs" and "Placeholder credentials are refused". It appends to the root `CLAUDE.md` and never overrides it.

## Environment Variables

### Required

| Variable | Description |
|----------|-------------|
| `DB_PASSWORD` | PostgreSQL password |
| `JWT_SECRET` | JWT signing secret |

### Optional (with defaults)

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `8080` | API server port |
| `ENV` | `development` | Environment (development/production/test) |
| `DB_HOST` | `localhost` | PostgreSQL host |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_NAME` | `sub12` | Database name |
| `DB_USER` | `sub12` | Database user |
| `DB_SSLMODE` | `disable` | libpq TLS mode. Production refuses anything unencrypted unless `DB_ALLOW_INSECURE_LOCAL_NETWORK=true` — see "Placeholder credentials are refused" |
| `DB_ALLOW_INSECURE_LOCAL_NETWORK` | `false` | The operator asserting Postgres is not reachable off-host, which is the only way past the production TLS check. Set by `docker-compose.yml` for the topology it defines. Never set it for a managed database |
| `WEB_PORT` | `3000` | Host port the frontend container publishes. Point a reverse proxy here |
| `IMAGE_REPO` | `ghcr.io/eyupio` | Registry prefix for the two images, so a fork runs its own without editing `docker-compose.yml` |
| `REDIS_URL` | `redis://localhost:6379` | Redis connection URL |
| `JWT_EXPIRY_HOURS` | `24` | JWT token expiry in hours |
| `PASSWORD_RESET_TTL_MINUTES` | `60` | Password reset token TTL |
| `SITE_URL` | `https://sub12.io` | Canonical public host. `PASSWORD_RESET_URL` and `EVENT_INVITATION_URL` are derived from this when unset. Override to `http://localhost:5173` in dev so emailed links open the local Vite server. |
| `PASSWORD_RESET_URL` | *(derived from `SITE_URL`)* | Frontend password reset page URL. Production must not contain `localhost` — the backend refuses to start if it does. |
| `EVENT_INVITATION_URL` | *(derived from `SITE_URL`)* | Base URL for event invitation accept pages; token is appended as `/{token}`. Production must not contain `localhost`. |
| `CORS_ORIGIN` | `http://localhost:5173` | Allowed CORS origin |
| `SEED_ADMIN` | `false` | Auto-seed admin user on startup |
| `ADMIN_PASSWORD` | *(empty)* | Password for seeded admin user |
| `GEOCODE_URL` | `https://nominatim.openstreetmap.org` | Nominatim-compatible endpoint used to name picked coordinates. Empty disables reverse geocoding; the UI then shows coordinates. |
| `GEOCODE_USER_AGENT` | *(derived from `SITE_URL`)* | Identifies us to that endpoint, as Nominatim's usage policy requires. |
| `FCM_CREDENTIALS_JSON` | *(empty)* | Firebase service-account JSON for push delivery (FCM HTTP v1). When empty, device tokens are still stored but no push is sent (no-op sender). |
| `FRONTEND_ORIGIN` | `http://frontend:8080` | Internal URL the backend fetches the SPA `index.html` from so it can inject per-page Open Graph tags. Point it at the frontend container; every share link and every page in `StaticPages` degrades to a holding page if it can't be reached. |
| `DEFAULT_AVATAR_URL` | *(empty)* | Absolute URL used as the avatar in emails and share cards when a user has none. Covered by the `Validate()` localhost guard. |
| `INDEXNOW_KEY` | *(empty)* | IndexNow submission key. Empty disables pinging search engines on publish. |
| `INDEXNOW_KEY_LOCATION` | *(derived)* | URL of the key file; the backend serves it at `/{key}.txt`. |
| `TRUSTED_PROXY_HOPS` | `1` | Number of reverse proxies between the client and this backend. The router walks `X-Forwarded-For` right-to-left past that many hops and keys auth rate limits on the entry the trusted proxy appended, so a client-supplied header cannot shift the bucket. Set 0 only for direct exposure. |
| `RATELIMIT_ENABLED` | `true` | Master switch for `middleware/ratelimit.go` (Redis-backed, per-user, per-minute). |
| `RATELIMIT_AUTH_PER_MIN` | `10` | Login/register/reset attempts. Keyed on IP, not user. |
| `RATELIMIT_FOLLOW_PER_MIN` | `10` | Follow/unfollow. |
| `RATELIMIT_COMMENT_PER_MIN` | `20` | Comment writes. |
| `RATELIMIT_POST_PER_MIN` | `10` | Post creation. |
| `RATELIMIT_REPORT_PER_MIN` | `5` | Content reports. |
| `RATELIMIT_LIKE_PER_MIN` | `60` | Likes. |
| `RATELIMIT_SOCIAL_TOGGLE_PER_MIN` | `30` | Other social toggles. |
| `RATELIMIT_GEOCODE_PER_MIN` | `30` | Reverse-geocode lookups per user, on top of the global one-per-second pacing. |
| `MODERATION_FLAG_GRACE` | `48h` | How long an author has to amend a flagged comment or post before the sweeper hides it. |
| `MODERATION_SWEEP_INTERVAL` | `15m` | How often that sweeper runs. |

`Validate()` only refuses a localhost value when `ENV=production`, and only for
the four URL fields listed in it — see "Outgoing public URLs".

## Outgoing public URLs

Any link sent to a user via email, push, or other out-of-band channel **must** be built from a config field. Never hard-code a host, and never let one default to `localhost` in production.

- Add new such config to `backend/internal/config/config.go` with an empty default.
- Derive it from `SITE_URL` in `applyDerivedDefaults()` when the specific env var is unset, so a single `SITE_URL` change rolls out to every link type.
- Add the new field name to the `Validate()` localhost guard so production refuses to boot with a localhost link.
- Document the new env var in this file, in `.env.example`, and in `docker-compose.yml`.
- Existing examples to copy: `PasswordResetURL` (used in `backend/internal/service/auth.go` `buildResetLink`), `EventInvitationURL` (used in `backend/internal/service/event_invitation.go`), `DefaultAvatarURL`.

## Placeholder credentials are refused

`config.Validate()` only runs its checks when `ENV=production`, so local
development is unaffected by all of this. In production it reports **every**
problem at once via `errors.Join` — an operator bringing up a new deployment
should get the whole list in one failure, not discover the next one on each
restart after fixing the last.

The check that matters most: **the values in `.env.example` are public.** sub12's
source is open, so a deployment that kept the example `JWT_SECRET` can have a
token minted for any user id with the admin role — no password, no login form, no
rate limiter in the way. That is a complete authentication bypass, and the only
thing standing between a careless `cp .env.example .env` and it is this guard. So:

- `isPlaceholderSecret()` matches the `placeholderSecrets` list as a
  case-insensitive **substring**, so `changeme123` is caught as well as
  `changeme`. Empty counts too. When a new placeholder appears in `.env.example`,
  `docker-compose.yml` or the dev seed, add it to that list rather than writing
  another check — and keep `is_placeholder()` in `scripts/install.sh` in step.
- `JWT_SECRET` must additionally be at least `minSecretLength` (32) characters.
  Length alone is not the test: the `.env.example` value is 47 characters.
- `ADMIN_PASSWORD` is only checked while `SEED_ADMIN` is on, since an empty one
  with seeding off is the normal steady state.
- `CORS_ORIGIN` must not be `*`, empty or localhost. A wildcard is worse than
  useless here — the API sets `Access-Control-Allow-Credentials` so the refresh
  cookie is delivered, browsers refuse `*` on a credentialed request, and every
  user's token refresh would fail with nothing in the logs to explain it.

**`DB_SSLMODE` is the one check with an opt-out, deliberately.**
`postgres:16-alpine` serves no certificate unless one is mounted, and in the
shipped compose topology the database is on a private bridge with no published
port — so requiring TLS there would make the documented deployment fail out of
the box, and every operator would learn to reach for the override, which is
exactly how you train people to ignore it on the deployment where it matters.
Instead, an unencrypted connection is allowed only when
`DB_ALLOW_INSECURE_LOCAL_NETWORK=true` states that the database is not reachable
off-host. `docker-compose.yml` sets it, scoped to the topology it defines;
anything pointing at a managed database has to make that claim knowingly, and it
is grep-able afterwards. The error message names the opt-out, or an operator
running the shipped stack would be stuck with no way forward — a test pins that.

`docker-compose.yml` deliberately has **no `sub12.io` fallback** for
`PASSWORD_RESET_URL` / `EVENT_INVITATION_URL`: a fallback would email a
self-hoster's members password-reset links pointing at sub12.io, an
account-recovery flow silently sending people to somebody else's site.
`SITE_URL` is required and everything else derives from it.
