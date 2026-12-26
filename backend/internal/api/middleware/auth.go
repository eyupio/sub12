package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/rs/zerolog/log"

	"github.com/jnnngs/sub-12/backend/internal/service"
)

type contextKey string

const UserIDKey contextKey = "userID"
const UserRoleKey contextKey = "userRole"

// Authenticator resolves an access token to the account behind it, returning
// service.ErrInvalidToken when the caller has to sign in again.
type Authenticator interface {
	AuthenticateRequest(ctx context.Context, token string) (*service.AuthPrincipal, error)
}

// Authenticate validates the Bearer JWT and injects the user ID into the request context.
// Returns 401 if the token is missing or invalid.
func Authenticate(auth Authenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := bearerToken(r)
			if token == "" {
				http.Error(w, `{"error":"authorization required"}`, http.StatusUnauthorized)
				return
			}

			principal, err := auth.AuthenticateRequest(r.Context(), token)
			if err != nil && !errors.Is(err, service.ErrInvalidToken) {
				// Not the caller's fault: a 401 here would sign them out.
				log.Error().Err(err).Msg("authenticate request")
				RecordError(w, err)
				http.Error(w, `{"error":"could not verify the session"}`, http.StatusInternalServerError)
				return
			}
			if err != nil {
				http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), UserIDKey, principal.UserID)
			ctx = context.WithValue(ctx, UserRoleKey, principal.Role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// OptionalAuthenticate is like Authenticate but does not reject unauthenticated
// requests. If a valid Bearer token is present the user ID and role are injected
// into the context; otherwise the request proceeds without them.
func OptionalAuthenticate(auth Authenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := bearerToken(r)
			if token != "" {
				if principal, err := auth.AuthenticateRequest(r.Context(), token); err == nil {
					ctx := context.WithValue(r.Context(), UserIDKey, principal.UserID)
					ctx = context.WithValue(ctx, UserRoleKey, principal.Role)
					r = r.WithContext(ctx)
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// UserIDFromContext retrieves the authenticated user ID from context.
func UserIDFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(UserIDKey).(string)
	return id, ok
}

func UserRoleFromContext(ctx context.Context) (string, bool) {
	role, ok := ctx.Value(UserRoleKey).(string)
	return role, ok
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role, ok := UserRoleFromContext(r.Context())
		if !ok || role != "admin" {
			http.Error(w, `{"error":"admin access required"}`, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(h, "Bearer ")
}
