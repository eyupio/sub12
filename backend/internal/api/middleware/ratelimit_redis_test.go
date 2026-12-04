package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRedisLimiter(t testing.TB, perMin int) (*RateLimiter, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewRateLimiter(RateLimitConfig{Enabled: true, AuthPerMin: perMin}, rdb), mr
}

func TestRateLimiterRedisCountsSetsAWindowAndThrottles(t *testing.T) {
	rl, mr := newRedisLimiter(t, 2)
	handler := rl.Limit("auth")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	hit := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
		req.RemoteAddr = "203.0.113.5:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	assert.Equal(t, http.StatusOK, hit().Code)
	key := "rl:auth:ip:203.0.113.5"
	// The counter must carry a one-minute expiry, or it becomes permanent.
	assert.Equal(t, time.Minute, mr.TTL(key))
	assert.Equal(t, http.StatusOK, hit().Code)

	rec := hit()
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "60", rec.Header().Get("Retry-After"))
	got, err := mr.Get(key)
	require.NoError(t, err)
	assert.Equal(t, "3", got)
}

// A key left without a TTL (seeded by hand, or after a failed EXPIRE) must
// gain one on the next request rather than counting forever.
func TestRateLimiterRedisRecoversAKeyWithoutExpiry(t *testing.T) {
	rl, mr := newRedisLimiter(t, 5)
	key := "rl:auth:ip:203.0.113.6"
	require.NoError(t, mr.Set(key, "1"))
	handler := rl.Limit("auth")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	req.RemoteAddr = "203.0.113.6:12345"
	handler.ServeHTTP(httptest.NewRecorder(), req)
	assert.Equal(t, time.Minute, mr.TTL(key))
}

func BenchmarkRateLimiterRedisAllowed(b *testing.B) {
	rl, _ := newRedisLimiter(b, 1<<30)
	handler := rl.Limit("auth")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	req.RemoteAddr = "203.0.113.5:12345"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}
}
