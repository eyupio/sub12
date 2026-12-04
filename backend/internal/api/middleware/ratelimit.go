package middleware

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/redis/go-redis/v9"
)

// RateLimitConfig holds the per-bucket limits read from envconfig.
type RateLimitConfig struct {
	Enabled            bool
	FollowPerMin       int
	CommentPerMin      int
	PostPerMin         int
	ReportPerMin       int
	LikePerMin         int
	SocialTogglePerMin int
	AuthPerMin         int
	GeocodePerMin      int
}

// RateLimiter is a simple token-bucket per (bucket, user) that prefers Redis
// when available and falls back to in-process counters. Admins are exempt.
type RateLimiter struct {
	cfg    RateLimitConfig
	rdb    *redis.Client
	memory sync.Map // key: "bucket:user" → *memBucket
}

type memBucket struct {
	mu       sync.Mutex
	count    int
	windowAt time.Time
}

func NewRateLimiter(cfg RateLimitConfig, rdb *redis.Client) *RateLimiter {
	return &RateLimiter{cfg: cfg, rdb: rdb}
}

// Limit applies the bucket's per-minute limit to the incoming request. If
// limit is 0 or the middleware is disabled it is a no-op. Admins are exempt.
func (rl *RateLimiter) Limit(bucket string) func(http.Handler) http.Handler {
	limit := rl.bucketLimit(bucket)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !rl.cfg.Enabled || limit <= 0 {
				next.ServeHTTP(w, r)
				return
			}
			role, _ := UserRoleFromContext(r.Context())
			if role == "admin" {
				next.ServeHTTP(w, r)
				return
			}
			userID, ok := UserIDFromContext(r.Context())
			var key string
			if ok {
				key = fmt.Sprintf("rl:%s:u:%s", bucket, userID)
			} else {
				// Unauthenticated (e.g. /auth/*) — key by client IP. See
				// clientIP below: with ClientIPFromXFFTrustedProxies wired in
				// the router, a header a direct client appended cannot win
				// over the IP the trusted proxy wrote, so the bucket is
				// stable per real client.
				key = fmt.Sprintf("rl:%s:ip:%s", bucket, clientIP(r))
			}
			allowed, retryAfter := rl.check(r, key, limit)
			if !allowed {
				// Ceiling-divide to seconds — a sub-second TTL would
				// otherwise round down to 0 and send the client into an
				// immediate spin-retry.
				secs := int((retryAfter + time.Second - 1) / time.Second)
				if secs < 1 {
					secs = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				http.Error(w, `{"error":"rate limit exceeded"}`, http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (rl *RateLimiter) bucketLimit(bucket string) int {
	switch bucket {
	case "follow":
		return rl.cfg.FollowPerMin
	case "comment":
		return rl.cfg.CommentPerMin
	case "post":
		return rl.cfg.PostPerMin
	case "report":
		return rl.cfg.ReportPerMin
	case "like":
		return rl.cfg.LikePerMin
	case "social_toggle":
		return rl.cfg.SocialTogglePerMin
	case "auth":
		return rl.cfg.AuthPerMin
	case "geocode":
		return rl.cfg.GeocodePerMin
	}
	return 0
}

// clientIP extracts the best-effort client IP from the request. When
// ClientIPFromXFFTrustedProxies is wired into the router it walks
// X-Forwarded-For right-to-left past the configured number of trusted hops
// and stashes the result in the context, so a client-supplied XFF entry can
// never win over the IP the trusted proxy appended. When that middleware is
// not in the chain (unit tests, or an operator who set TRUSTED_PROXY_HOPS=0)
// we fall back to the TCP peer in r.RemoteAddr, which no header can forge.
func clientIP(r *http.Request) string {
	if ip := chimiddleware.GetClientIP(r.Context()); ip != "" {
		return ip
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func (rl *RateLimiter) check(r *http.Request, key string, limit int) (bool, time.Duration) {
	if rl.rdb != nil {
		ctx := r.Context()
		// INCR and EXPIRE NX travel in one pipeline: every rate-limited
		// request pays one Redis round trip instead of two. ExpireNX is
		// idempotent: it sets the TTL only if the key has no existing
		// expiry, so it recovers when an earlier Expire failed or when the
		// key was seeded without a TTL (Redis debugging, DUMP/RESTORE,
		// etc.), preventing the key from becoming a permanent counter. Its
		// error is ignored, as before; only the INCR result decides.
		var incr *redis.IntCmd
		_, _ = rl.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
			incr = p.Incr(ctx, key)
			p.ExpireNX(ctx, key, time.Minute)
			return nil
		})
		count, err := incr.Result()
		if err == nil {
			if int(count) > limit {
				ttl, _ := rl.rdb.TTL(ctx, key).Result()
				if ttl <= 0 {
					ttl = time.Minute
				}
				return false, ttl
			}
			return true, 0
		}
		// Redis unhealthy — fall through to memory.
	}
	return rl.checkMemory(key, limit)
}

func (rl *RateLimiter) checkMemory(key string, limit int) (bool, time.Duration) {
	now := time.Now()
	v, _ := rl.memory.LoadOrStore(key, &memBucket{windowAt: now})
	b := v.(*memBucket)
	b.mu.Lock()
	defer b.mu.Unlock()
	if now.Sub(b.windowAt) >= time.Minute {
		b.count = 0
		b.windowAt = now
	}
	b.count++
	if b.count > limit {
		return false, time.Minute - now.Sub(b.windowAt)
	}
	return true, 0
}
