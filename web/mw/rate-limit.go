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
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/redis/rueidis"
	"go.uber.org/zap"

	"github.com/bangumi/server/config"
	"github.com/bangumi/server/internal/pkg/logger"
	"github.com/bangumi/server/web/accessor"
	"github.com/bangumi/server/web/res"
)

//go:embed ban.lua
var rateLimitLua string

// rateLimiter abstracts the Redis Lua script execution for testability.
type rateLimiter interface {
	exec(ctx context.Context, longBanKey, rateLimitKey string) (banned int64, current int64, ttl int64, err error)
}

type luaRateLimiter struct {
	script *rueidis.Lua
	r      rueidis.Client
	args   []string
}

func (l *luaRateLimiter) exec(ctx context.Context, longBanKey, rateLimitKey string) (int64, int64, int64, error) {
	result, err := l.script.Exec(ctx, l.r, []string{longBanKey, rateLimitKey}, l.args).AsIntSlice()
	if err != nil {
		return 0, 0, 0, err
	}
	if len(result) != 3 {
		return 0, 0, 0, fmt.Errorf("rate-limit lua returned %d values, expected 3", len(result))
	}
	return result[0], result[1], result[2], nil
}

func RateLimit(cfg config.AppConfig, r rueidis.Client) echo.MiddlewareFunc {
	script := rueidis.NewLuaScript(rateLimitLua)

	args := []string{
		fmt.Sprintf("%d", cfg.RateLimit.LimitLongTime/time.Second),
		fmt.Sprintf("%d", cfg.RateLimit.LimitWindow/time.Second),
		fmt.Sprintf("%d", cfg.RateLimit.LimitCount),
	}

	limiter := &luaRateLimiter{script: script, r: r, args: args}

	return rateLimitHandler(cfg, limiter)
}

func rateLimitHandler(cfg config.AppConfig, limiter rateLimiter) echo.MiddlewareFunc {
	limitCount := cfg.RateLimit.LimitCount

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			ip := c.RealIP()
			u := accessor.GetFromCtx(c)

			var longBanKey string
			var rateLimitKey string

			if u.Login {
				longBanKey = "chii:rate-limit:long:3:u:" + strconv.FormatUint(uint64(u.ID), 10)
				rateLimitKey = "chii:rate-limit:rate:3:u:" + strconv.FormatUint(uint64(u.ID), 10)
			} else {
				longBanKey = "chii:rate-limit:long:3:ip:" + ip
				rateLimitKey = "chii:rate-limit:rate:3:ip:" + ip
			}

			banned, current, ttl, err := limiter.exec(c.Request().Context(), longBanKey, rateLimitKey)
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					logger.Error("failed to apply rate limit", zap.Error(err))
				}
				return err
			}

			// Set rate limit headers on every response.
			header := c.Response().Header()
			header.Set("X-RateLimit-Limit", strconv.FormatUint(uint64(limitCount), 10))

			remaining := int64(limitCount) - current
			if remaining < 0 {
				remaining = 0
			}
			header.Set("X-RateLimit-Remaining", strconv.FormatInt(remaining, 10))

			resetAt := time.Now().Add(time.Duration(ttl) * time.Second).Unix()
			header.Set("X-RateLimit-Reset", strconv.FormatInt(resetAt, 10))

			if banned != 0 {
				header.Set("Retry-After", strconv.FormatInt(ttl, 10))

				return c.JSON(http.StatusTooManyRequests,
					res.Error{
						Title:       "Too Many Request",
						Description: `too many request, you have be rate limited`,
					},
				)
			}

			return next(c)
		}
	}
}
