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

func RateLimit(cfg config.AppConfig, r rueidis.Client) echo.MiddlewareFunc {
	script := rueidis.NewLuaScript(rateLimitLua)

	args := []string{
		fmt.Sprintf("%d", cfg.RateLimit.LimitLongTime/time.Second),
		fmt.Sprintf("%d", cfg.RateLimit.LimitWindow/time.Second),
		fmt.Sprintf("%d", cfg.RateLimit.LimitCount),
	}

	limit := int64(cfg.RateLimit.LimitCount)
	limitStr := strconv.FormatInt(limit, 10)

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

			results, err := script.Exec(c.Request().Context(), r, []string{longBanKey, rateLimitKey}, args).ToArray()
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					logger.Error("failed to apply rate limit", zap.Error(err))
				}
				return err
			}

			if len(results) < 4 {
				logger.Error("unexpected rate limit lua result length", zap.Int("len", len(results)))
				return next(c)
			}

			banned, _ := results[0].ToInt64()
			current, _ := results[1].ToInt64()
			windowTTL, _ := results[2].ToInt64()
			banTTL, _ := results[3].ToInt64()

			h := c.Response().Header()
			h.Set("X-RateLimit-Limit", limitStr)

			if banned != 0 {
				h.Set("X-RateLimit-Remaining", "0")
				if banTTL > 0 {
					retryAfter := strconv.FormatInt(banTTL, 10)
					h.Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Unix()+banTTL, 10))
					h.Set("Retry-After", retryAfter)
				}
				return c.JSON(http.StatusTooManyRequests,
					res.Error{
						Title:       "Too Many Request",
						Description: `too many request, you have be rate limited`,
					},
				)
			}

			remaining := limit - current
			if remaining < 0 {
				remaining = 0
			}
			h.Set("X-RateLimit-Remaining", strconv.FormatInt(remaining, 10))
			if windowTTL > 0 {
				h.Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Unix()+windowTTL, 10))
			}

			return next(c)
		}
	}
}
