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

package mw_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"

	"github.com/bangumi/server/config"
	"github.com/bangumi/server/internal/auth"
	"github.com/bangumi/server/internal/pkg/test"
	"github.com/bangumi/server/web/accessor"
	"github.com/bangumi/server/web/internal/ctxkey"
	"github.com/bangumi/server/web/mw"
)

func newTestConfig(count uint, window, longTime time.Duration) config.AppConfig {
	var cfg config.AppConfig
	cfg.RateLimit.LimitCount = count
	cfg.RateLimit.LimitWindow = window
	cfg.RateLimit.LimitLongTime = longTime
	return cfg
}

func TestRateLimit_Headers(t *testing.T) {
	t.Parallel()
	r := test.GetRedis(t)

	cfg := newTestConfig(100, 10*time.Minute, 1*time.Hour)
	ip := "10.0.0.1"

	// clean up keys before test
	longKey := "chii:rate-limit:long:3:ip:" + ip
	rateKey := "chii:rate-limit:rate:3:ip:" + ip
	ctx := context.Background()
	require.NoError(t, r.Do(ctx, r.B().Del().Key(longKey).Build()).Error())
	require.NoError(t, r.Do(ctx, r.B().Del().Key(rateKey).Build()).Error())

	app := echo.New()
	app.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			a := &accessor.Accessor{Login: false}
			c.Set(ctxkey.User, a)
			return next(c)
		}
	})
	app.Use(mw.RateLimit(cfg, r))
	app.GET("/", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", ip)
	resp := httptest.NewRecorder()

	app.ServeHTTP(resp, req)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "100", resp.Header().Get("X-RateLimit-Limit"))
	require.Equal(t, "99", resp.Header().Get("X-RateLimit-Remaining"))
	require.NotEmpty(t, resp.Header().Get("X-RateLimit-Reset"))
	require.Empty(t, resp.Header().Get("Retry-After"))

	// parse reset to ensure it's a valid future timestamp
	resetStr := resp.Header().Get("X-RateLimit-Reset")
	resetUnix, err := strconv.ParseInt(resetStr, 10, 64)
	require.NoError(t, err)
	require.Greater(t, resetUnix, time.Now().Unix()-1)
}

func TestRateLimit_RemainingDecreases(t *testing.T) {
	t.Parallel()
	r := test.GetRedis(t)

	cfg := newTestConfig(10, 10*time.Minute, 1*time.Hour)
	ip := "10.0.0.2"

	longKey := "chii:rate-limit:long:3:ip:" + ip
	rateKey := "chii:rate-limit:rate:3:ip:" + ip
	ctx := context.Background()
	require.NoError(t, r.Do(ctx, r.B().Del().Key(longKey).Build()).Error())
	require.NoError(t, r.Do(ctx, r.B().Del().Key(rateKey).Build()).Error())

	app := echo.New()
	app.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			a := &accessor.Accessor{Login: false}
			c.Set(ctxkey.User, a)
			return next(c)
		}
	})
	app.Use(mw.RateLimit(cfg, r))
	app.GET("/", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	for i := range 3 {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
		req.Header.Set("X-Forwarded-For", ip)
		resp := httptest.NewRecorder()
		app.ServeHTTP(resp, req)

		require.Equal(t, http.StatusOK, resp.Code)
		expected := strconv.Itoa(10 - (i + 1))
		require.Equal(t, expected, resp.Header().Get("X-RateLimit-Remaining"))
	}
}

func TestRateLimit_ExceedsLimit(t *testing.T) {
	t.Parallel()
	r := test.GetRedis(t)

	cfg := newTestConfig(3, 10*time.Minute, 1*time.Hour)
	ip := "10.0.0.3"

	longKey := "chii:rate-limit:long:3:ip:" + ip
	rateKey := "chii:rate-limit:rate:3:ip:" + ip
	ctx := context.Background()
	require.NoError(t, r.Do(ctx, r.B().Del().Key(longKey).Build()).Error())
	require.NoError(t, r.Do(ctx, r.B().Del().Key(rateKey).Build()).Error())

	app := echo.New()
	app.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			a := &accessor.Accessor{Login: false}
			c.Set(ctxkey.User, a)
			return next(c)
		}
	})
	app.Use(mw.RateLimit(cfg, r))
	app.GET("/", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	// exhaust the limit
	for range 3 {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
		req.Header.Set("X-Forwarded-For", ip)
		resp := httptest.NewRecorder()
		app.ServeHTTP(resp, req)
		require.Equal(t, http.StatusOK, resp.Code)
	}

	// the 4th request should be rate limited
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", ip)
	resp := httptest.NewRecorder()
	app.ServeHTTP(resp, req)

	require.Equal(t, http.StatusTooManyRequests, resp.Code)
	require.Equal(t, "3", resp.Header().Get("X-RateLimit-Limit"))
	require.Equal(t, "0", resp.Header().Get("X-RateLimit-Remaining"))
	require.NotEmpty(t, resp.Header().Get("Retry-After"))
	require.NotEmpty(t, resp.Header().Get("X-RateLimit-Reset"))

	retryAfter, err := strconv.ParseInt(resp.Header().Get("Retry-After"), 10, 64)
	require.NoError(t, err)
	require.Greater(t, retryAfter, int64(0))
	// should be close to 1 hour (3600s)
	require.LessOrEqual(t, retryAfter, int64(3600))
}

func TestRateLimit_LongBan(t *testing.T) {
	t.Parallel()
	r := test.GetRedis(t)

	cfg := newTestConfig(100, 10*time.Minute, 1*time.Hour)
	ip := "10.0.0.4"

	longKey := "chii:rate-limit:long:3:ip:" + ip
	rateKey := "chii:rate-limit:rate:3:ip:" + ip
	ctx := context.Background()
	require.NoError(t, r.Do(ctx, r.B().Del().Key(rateKey).Build()).Error())

	// manually set a long ban with 300s TTL
	require.NoError(t, r.Do(ctx, r.B().Set().Key(longKey).Value("1").Ex(300*time.Second).Build()).Error())

	app := echo.New()
	app.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			a := &accessor.Accessor{Login: false}
			c.Set(ctxkey.User, a)
			return next(c)
		}
	})
	app.Use(mw.RateLimit(cfg, r))
	app.GET("/", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", ip)
	resp := httptest.NewRecorder()
	app.ServeHTTP(resp, req)

	require.Equal(t, http.StatusTooManyRequests, resp.Code)
	require.Equal(t, "100", resp.Header().Get("X-RateLimit-Limit"))
	require.Equal(t, "0", resp.Header().Get("X-RateLimit-Remaining"))
	require.NotEmpty(t, resp.Header().Get("Retry-After"))

	retryAfter, err := strconv.ParseInt(resp.Header().Get("Retry-After"), 10, 64)
	require.NoError(t, err)
	// should be around 300s (we just set it)
	require.Greater(t, retryAfter, int64(290))
	require.LessOrEqual(t, retryAfter, int64(300))
}

func TestRateLimit_LoginUser(t *testing.T) {
	t.Parallel()
	r := test.GetRedis(t)

	cfg := newTestConfig(10, 10*time.Minute, 1*time.Hour)
	var userID uint32 = 99999

	longKey := "chii:rate-limit:long:3:u:" + strconv.FormatUint(uint64(userID), 10)
	rateKey := "chii:rate-limit:rate:3:u:" + strconv.FormatUint(uint64(userID), 10)
	ctx := context.Background()
	require.NoError(t, r.Do(ctx, r.B().Del().Key(longKey).Build()).Error())
	require.NoError(t, r.Do(ctx, r.B().Del().Key(rateKey).Build()).Error())

	app := echo.New()
	app.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			a := &accessor.Accessor{Login: true}
			a.Auth = auth.Auth{ID: userID}
			c.Set(ctxkey.User, a)
			return next(c)
		}
	})
	app.Use(mw.RateLimit(cfg, r))
	app.GET("/", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	resp := httptest.NewRecorder()
	app.ServeHTTP(resp, req)

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "10", resp.Header().Get("X-RateLimit-Limit"))
	require.Equal(t, "9", resp.Header().Get("X-RateLimit-Remaining"))

	// verify the user key was used (not IP key) by checking Redis
	val, err := r.Do(ctx, r.B().Get().Key(rateKey).Build()).ToString()
	require.NoError(t, err)
	require.Equal(t, "1", val)
}
