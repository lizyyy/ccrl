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

package subject_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/trim21/htest"

	"github.com/bangumi/server/internal/auth"
	"github.com/bangumi/server/internal/mocks"
	"github.com/bangumi/server/internal/model"
	"github.com/bangumi/server/internal/tag"
	"github.com/bangumi/server/web/accessor"
	subjectHandler "github.com/bangumi/server/web/handler/subject"
	"github.com/bangumi/server/web/internal/ctxkey"
	"github.com/bangumi/server/web/req"
	"github.com/bangumi/server/web/res"
)

func makeSubjects(startID, count int) []model.Subject {
	s := make([]model.Subject, count)
	for i := range s {
		s[i] = model.Subject{ID: model.SubjectID(startID + i)}
	}
	return s
}

type cursorResponse struct {
	Data       []map[string]any `json:"data"`
	Total      int64            `json:"total"`
	Limit      int              `json:"limit"`
	Cursor     string           `json:"cursor"`
	NextCursor string           `json:"next_cursor"`
}

func newBrowseApp(t *testing.T, subjectMock *mocks.SubjectCachedRepo) *echo.Echo {
	t.Helper()

	tagMock := mocks.NewTagRepo(t)
	tagMock.EXPECT().GetByIDs(mock.Anything, mock.Anything).
		Return(map[model.SubjectID][]tag.Tag{}, nil).Maybe()

	e := echo.New()
	e.HTTPErrorHandler = func(c *echo.Context, err error) {
		var httpErr res.HTTPError
		if errors.As(err, &httpErr) {
			_ = c.JSON(httpErr.Code, map[string]string{"message": httpErr.Msg})
			return
		}
		_ = c.JSON(http.StatusInternalServerError, map[string]string{"message": err.Error()})
	}
	g := e.Group("", func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set(ctxkey.User, &accessor.Accessor{Auth: auth.Auth{}})
			return next(c)
		}
	})

	s, err := subjectHandler.New(nil, subjectMock, nil, nil, nil, tagMock)
	require.NoError(t, err)
	s.Routes(g)
	return e
}

func TestBrowse_Cursor_FirstPage(t *testing.T) {
	t.Parallel()

	m := mocks.NewSubjectCachedRepo(t)
	m.EXPECT().Count(mock.Anything, mock.Anything).Return(int64(50), nil)
	m.EXPECT().Browse(mock.Anything, mock.Anything, 30, 0).Return(makeSubjects(1, 30), nil)

	app := newBrowseApp(t, m)

	var r cursorResponse
	htest.New(t, app).
		Get("/subjects?type=2&cursor=").
		JSON(&r).
		ExpectCode(http.StatusOK)

	require.Equal(t, int64(50), r.Total)
	require.Equal(t, 30, r.Limit)
	require.Len(t, r.Data, 30)
	require.Equal(t, "", r.Cursor)
	require.NotEmpty(t, r.NextCursor)

	cur, err := req.DecodeCursor(r.NextCursor)
	require.NoError(t, err)
	require.Equal(t, 30, cur.Offset)
	require.Equal(t, 30, cur.Limit)
}

func TestBrowse_Cursor_NextPage(t *testing.T) {
	t.Parallel()

	cursor := req.EncodeCursor(req.BrowseCursor{Offset: 30, Limit: 10})

	m := mocks.NewSubjectCachedRepo(t)
	m.EXPECT().Count(mock.Anything, mock.Anything).Return(int64(50), nil)
	m.EXPECT().Browse(mock.Anything, mock.Anything, 10, 30).Return(makeSubjects(31, 10), nil)

	app := newBrowseApp(t, m)

	var r cursorResponse
	htest.New(t, app).
		Get("/subjects?type=2&cursor=" + cursor).
		JSON(&r).
		ExpectCode(http.StatusOK)

	require.Equal(t, int64(50), r.Total)
	require.Equal(t, 10, r.Limit)
	require.Len(t, r.Data, 10)
	require.Equal(t, cursor, r.Cursor)
	require.NotEmpty(t, r.NextCursor)

	cur, err := req.DecodeCursor(r.NextCursor)
	require.NoError(t, err)
	require.Equal(t, 40, cur.Offset)
	require.Equal(t, 10, cur.Limit)
}

func TestBrowse_Cursor_LastPage(t *testing.T) {
	t.Parallel()

	cursor := req.EncodeCursor(req.BrowseCursor{Offset: 45, Limit: 10})

	m := mocks.NewSubjectCachedRepo(t)
	m.EXPECT().Count(mock.Anything, mock.Anything).Return(int64(50), nil)
	m.EXPECT().Browse(mock.Anything, mock.Anything, 10, 45).Return(makeSubjects(46, 5), nil)

	app := newBrowseApp(t, m)

	var r cursorResponse
	htest.New(t, app).
		Get("/subjects?type=2&cursor=" + cursor).
		JSON(&r).
		ExpectCode(http.StatusOK)

	require.Equal(t, int64(50), r.Total)
	require.Equal(t, 10, r.Limit)
	require.Len(t, r.Data, 5)
	require.Equal(t, cursor, r.Cursor)
	require.Empty(t, r.NextCursor)
}

func TestBrowse_Cursor_Invalid(t *testing.T) {
	t.Parallel()

	m := mocks.NewSubjectCachedRepo(t)
	app := newBrowseApp(t, m)

	htest.New(t, app).
		Get("/subjects?type=2&cursor=not-valid-base64!!").
		ExpectCode(http.StatusBadRequest)
}
