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

package req

import (
	"encoding/base64"
	"encoding/json"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/bangumi/server/web/res"
)

type PageQuery struct {
	Limit  int
	Offset int
}

func (q PageQuery) Check(count int64) error {
	if q.Offset > int(count) {
		return res.BadRequest("offset should be less than or equal to " + strconv.FormatInt(count, 10))
	}

	return nil
}

// GetPageQuerySoftLimit apply soft limit on query without error.
func GetPageQuerySoftLimit(c *echo.Context, defaultLimit int, maxLimit int) (PageQuery, error) {
	q := PageQuery{Limit: defaultLimit}
	var err error

	raw := c.QueryParam("limit")
	if raw != "" {
		q.Limit, err = strconv.Atoi(raw)
		if err != nil {
			return q, res.BadRequest("can't parse query args limit as int: " + strconv.Quote(raw))
		}

		if q.Limit <= 0 {
			return q, res.BadRequest("limit should be greater than zero")
		}

		if q.Limit > maxLimit {
			q.Limit = maxLimit
		}
	}

	raw = c.QueryParam("offset")
	if raw != "" {
		q.Offset, err = strconv.Atoi(raw)
		if err != nil {
			return q, res.BadRequest("can't parse query args offset as int: " + strconv.Quote(raw))
		}

		if q.Offset < 0 {
			return q, res.BadRequest("offset should be greater than or equal to 0")
		}
	}

	return q, nil
}

func GetPageQuery(c *echo.Context, defaultLimit int, maxLimit int) (PageQuery, error) {
	q := PageQuery{Limit: defaultLimit}
	var err error

	raw := c.QueryParam("limit")
	if raw != "" {
		q.Limit, err = strconv.Atoi(raw)
		if err != nil {
			return q, res.BadRequest("can't parse query args limit as int: " + strconv.Quote(raw))
		}

		if q.Limit > maxLimit {
			return q, res.BadRequest("limit should less equal than " + strconv.Itoa(maxLimit))
		}
		if q.Limit <= 0 {
			return q, res.BadRequest("limit should be greater than zero")
		}
	}

	raw = c.QueryParam("offset")
	if raw != "" {
		q.Offset, err = strconv.Atoi(raw)
		if err != nil {
			return q, res.BadRequest("can't parse query args offset as int: " + strconv.Quote(raw))
		}

		if q.Offset < 0 {
			return q, res.BadRequest("offset should be greater than or equal to 0")
		}
	}

	return q, nil
}

const DefaultPageLimit = 30
const DefaultMaxPageLimit = 100

const EpisodeDefaultLimit = 100
const EpisodeMaxLimit = 1000

type BrowseCursor struct {
	Offset int `json:"o"`
	Limit  int `json:"l"`
}

func EncodeCursor(c BrowseCursor) string {
	b, _ := json.Marshal(c)
	return base64.URLEncoding.EncodeToString(b)
}

func DecodeCursor(s string) (BrowseCursor, error) {
	b, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		return BrowseCursor{}, res.BadRequest("invalid cursor")
	}
	var c BrowseCursor
	if err := json.Unmarshal(b, &c); err != nil {
		return BrowseCursor{}, res.BadRequest("invalid cursor")
	}
	if c.Offset < 0 || c.Limit <= 0 {
		return BrowseCursor{}, res.BadRequest("invalid cursor")
	}
	return c, nil
}
