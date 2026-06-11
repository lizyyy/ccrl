// SPDX-License-Identifier: AGPL-3.0-only
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, version 3.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
// See the GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>

package mw

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"

	"github.com/bangumi/server/config"
	"github.com/bangumi/server/internal/auth"
	"github.com/bangumi/server/web/accessor"
	"github.com/bangumi/server/web/internal/ctxkey"
)

// mockRateLimiter implements the rateLimiter interface for testing.
type mockRateLimiter struct {
	banned  int64
	current int64
	ttl     int64
	err     error

	// captured keys for assertions
	lastLongBanKey   string
	lastRateLimitKey string
}

func (m *mockRateLimiter) exec(
	_ context.Context, longBanKey, rateLimitKey string,
) (int64, int64, int64, error) {
	m.lastLongBanKey = longBanKey
	m.lastRateLimitKey = rateLimitKey
	return m.banned, m.current, m.ttl, m.err
}

func newTestConfig() config.AppConfig {
	var cfg config.AppConfig
	cfg.RateLimit.LimitCount = 100
	cfg.RateLimit.LimitWindow = 600_000_000_000  // 10min in nanoseconds
	cfg.RateLimit.LimitLongTime = 3_600_000_000_000 // 1h in nanoseconds
	return cfg
}

func setupApp(limiter rateLimiter, handler echo.HandlerFunc) *echo.Echo {
	cfg := newTestConfig()
	app := echo.New()
	app.Use(rateLimitHandler(cfg, limiter))
	app.GET("/test", handler)
	return app
}

func setAccessor(c *echo.Context, a *accessor.Accessor) {
	c.Set(ctxkey.User, a)
}

func okHandler(c *echo.Context) error {
	return c.String(http.StatusOK, "ok")
}

func TestRateLimit_AllowedRequest_SetsHeaders(t *testing.T) {
	t.Parallel()

	mock := &mockRateLimiter{banned: 0, current: 1, ttl: 590}
	app := setupApp(mock, okHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.RemoteAddr = "1.2.3.4:1234"
	resp := httptest.NewRecorder()

	app.ServeHTTP(resp, req)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "100", resp.Header().Get("X-RateLimit-Limit"))
	require.Equal(t, "99", resp.Header().Get("X-RateLimit-Remaining"))
	require.NotEmpty(t, resp.Header().Get("X-RateLimit-Reset"))
	require.Empty(t, resp.Header().Get("Retry-After"))
}

func TestRateLimit_NearLimit_RemainingIsLow(t *testing.T) {
	t.Parallel()

	mock := &mockRateLimiter{banned: 0, current: 95, ttl: 300}
	app := setupApp(mock, okHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.RemoteAddr = "1.2.3.4:1234"
	resp := httptest.NewRecorder()

	app.ServeHTTP(resp, req)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "100", resp.Header().Get("X-RateLimit-Limit"))
	require.Equal(t, "5", resp.Header().Get("X-RateLimit-Remaining"))
}

func TestRateLimit_AtExactLimit_RemainingIsZero(t *testing.T) {
	t.Parallel()

	mock := &mockRateLimiter{banned: 0, current: 100, ttl: 300}
	app := setupApp(mock, okHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.RemoteAddr = "1.2.3.4:1234"
	resp := httptest.NewRecorder()

	app.ServeHTTP(resp, req)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "0", resp.Header().Get("X-RateLimit-Remaining"))
}

func TestRateLimit_Banned_Returns429WithRetryAfter(t *testing.T) {
	t.Parallel()

	mock := &mockRateLimiter{banned: 1, current: 101, ttl: 3600}
	app := setupApp(mock, okHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.RemoteAddr = "1.2.3.4:1234"
	resp := httptest.NewRecorder()

	app.ServeHTTP(resp, req)

	require.Equal(t, http.StatusTooManyRequests, resp.Code)
	require.Equal(t, "3600", resp.Header().Get("Retry-After"))
	require.Equal(t, "100", resp.Header().Get("X-RateLimit-Limit"))
	require.Equal(t, "0", resp.Header().Get("X-RateLimit-Remaining"))
	require.NotEmpty(t, resp.Header().Get("X-RateLimit-Reset"))
}

func TestRateLimit_LongBanned_Returns429WithBanTTL(t *testing.T) {
	t.Parallel()

	// When already long-banned, current=0 and ttl is the remaining ban TTL.
	mock := &mockRateLimiter{banned: 1, current: 0, ttl: 1800}
	app := setupApp(mock, okHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.RemoteAddr = "1.2.3.4:1234"
	resp := httptest.NewRecorder()

	app.ServeHTTP(resp, req)

	require.Equal(t, http.StatusTooManyRequests, resp.Code)
	require.Equal(t, "1800", resp.Header().Get("Retry-After"))
}

func TestRateLimit_AnonymousUser_UsesIPKeys(t *testing.T) {
	t.Parallel()

	mock := &mockRateLimiter{banned: 0, current: 1, ttl: 590}
	app := setupApp(mock, okHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.RemoteAddr = "10.0.0.1:5678"
	resp := httptest.NewRecorder()

	app.ServeHTTP(resp, req)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "chii:rate-limit:long:3:ip:10.0.0.1", mock.lastLongBanKey)
	require.Equal(t, "chii:rate-limit:rate:3:ip:10.0.0.1", mock.lastRateLimitKey)
}

func TestRateLimit_LoginUser_UsesUserKeys(t *testing.T) {
	t.Parallel()

	mock := &mockRateLimiter{banned: 0, current: 1, ttl: 590}
	app := echo.New()
	app.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			a := &accessor.Accessor{}
			a.SetAuth(auth.Auth{Login: true, ID: 42})
			setAccessor(c, a)
			return next(c)
		}
	})
	app.Use(rateLimitHandler(newTestConfig(), mock))
	app.GET("/test", okHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	resp := httptest.NewRecorder()

	app.ServeHTTP(resp, req)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "chii:rate-limit:long:3:u:42", mock.lastLongBanKey)
	require.Equal(t, "chii:rate-limit:rate:3:u:42", mock.lastRateLimitKey)
}

func TestRateLimit_RedisError_ReturnsError(t *testing.T) {
	t.Parallel()

	mock := &mockRateLimiter{err: errors.New("redis connection failed")}
	app := setupApp(mock, okHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.RemoteAddr = "1.2.3.4:1234"
	resp := httptest.NewRecorder()

	app.ServeHTTP(resp, req)

	// When the limiter errors, the middleware returns the error (echo turns it into 500).
	require.Equal(t, http.StatusInternalServerError, resp.Code)
}

func TestRateLimit_ResetHeader_IsFutureUnixTimestamp(t *testing.T) {
	t.Parallel()

	mock := &mockRateLimiter{banned: 0, current: 10, ttl: 500}
	app := setupApp(mock, okHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.RemoteAddr = "1.2.3.4:1234"
	resp := httptest.NewRecorder()

	app.ServeHTTP(resp, req)

	resetStr := resp.Header().Get("X-RateLimit-Reset")
	resetVal, err := strconv.ParseInt(resetStr, 10, 64)
	require.NoError(t, err)
	// The reset timestamp should be in the future (at least 400 seconds from now).
	require.Greater(t, resetVal, int64(400))
}
