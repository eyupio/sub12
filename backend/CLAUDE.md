# Backend conventions

Scoped rules for `backend/`. They append to the root `CLAUDE.md` and never override it.

## Backend (Go)

- **Architecture:** Handler → Service → Repository (strict layer separation)
- **Error handling:** Return errors up the stack; handlers write HTTP responses, services return domain errors. An unexpected error goes through `writeInternalError(w, err, msg)`: the client gets `msg`, the request's log line gets `err`, and an unparseable ID becomes a 400
- **Logging:** Use `zerolog` structured logging; don't use `fmt.Printf` or `log.Printf`
- **Config:** All config via environment variables through `envconfig` struct tags
- **SQL:** Use `pgx` with parameterized queries (`$1`, `$2`). Never build SQL with string concatenation
- **Auth middleware:** `middleware.Authenticate(auth)` extracts user ID/role into context, reading the account on every request so a deleted or demoted user loses access at once; use `middleware.UserIDFromContext(ctx)` and `middleware.UserRoleFromContext(ctx)` to read them
- **Admin middleware:** `middleware.RequireAdmin` gates admin-only routes
- **Tests:** Use `testify` assertions. Test files go next to the code they test (e.g. `handler/health_test.go`, `service/score_card_test.go`)
- **Handler pattern:** One file per domain in `internal/api/handler/`. Constructor: `NewXxx(service)` returns handler struct. Methods are HTTP handler funcs.
- **Repository pattern:** One file per domain in `internal/repository/`. Direct pgx queries, no ORM.
- **Service pattern:** One file per domain in `internal/service/`. Business logic between handlers and repositories.
