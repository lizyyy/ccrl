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

package user

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/samber/lo"
	"github.com/trim21/errgo"

	"github.com/bangumi/server/ctrl"
	"github.com/bangumi/server/domain/gerr"
	"github.com/bangumi/server/internal/collections/domain/collection"
	"github.com/bangumi/server/internal/episode"
	"github.com/bangumi/server/internal/model"
	"github.com/bangumi/server/internal/pkg/null"
	"github.com/bangumi/server/web/accessor"
	"github.com/bangumi/server/web/req"
	"github.com/bangumi/server/web/res"
)

// EpisodeRange represents a [from, to] inclusive range of episode Sort values.
type EpisodeRange = [2]float32

type ReqEpisodeCollectionBatch struct {
	EpisodeID    []model.EpisodeID            `json:"episode_id"`
	Type         collection.EpisodeCollection `json:"type"`
	EpisodeRange null.Null[EpisodeRange]      `json:"episode_range"`
}

func (r ReqEpisodeCollectionBatch) Validate() error {
	hasIDs := len(r.EpisodeID) > 0
	hasRange := r.EpisodeRange.Set

	if hasIDs && hasRange {
		return res.BadRequest("episode_id and episode_range are mutually exclusive")
	}

	if !hasIDs && !hasRange {
		return res.BadRequest("episode_id or episode_range is required")
	}

	if hasRange {
		from, to := r.EpisodeRange.Value[0], r.EpisodeRange.Value[1]
		if from > to {
			return res.BadRequest(fmt.Sprintf(
				"episode_range[0] (%v) must be <= episode_range[1] (%v)", from, to))
		}
	}

	switch r.Type {
	case collection.EpisodeCollectionAll,
		collection.EpisodeCollectionWish,
		collection.EpisodeCollectionDone,
		collection.EpisodeCollectionDropped:
	default:
		return res.BadRequest(fmt.Sprintf("not valid episode collection type %d", r.Type))
	}

	return nil
}

// PatchEpisodeCollectionBatch
//
//	/v0/users/-/collections/:subject_id/episodes"
func (h User) PatchEpisodeCollectionBatch(c *echo.Context) error {
	var r ReqEpisodeCollectionBatch
	if err := c.Echo().JSONSerializer.Deserialize(c, &r); err != nil {
		return res.JSONError(c, err)
	}

	if err := r.Validate(); err != nil {
		return err
	}

	subjectID, err := req.ParseID(c.Param("subject_id"))
	if err != nil {
		return err
	}

	episodeIDs := r.EpisodeID

	// Resolve episode_range to episode IDs
	if r.EpisodeRange.Set {
		ids, err := h.resolveEpisodeRange(c.Request().Context(), subjectID, r.EpisodeRange.Value)
		if err != nil {
			if errors.Is(err, ctrl.ErrInvalidInput) {
				return res.BadRequest(err.Error())
			}
			return errgo.Wrap(err, "resolveEpisodeRange")
		}
		episodeIDs = ids
	}

	u := accessor.GetFromCtx(c)
	err = h.ctrl.UpdateEpisodesCollection(c.Request().Context(), u.Auth, subjectID, episodeIDs, r.Type)
	if err != nil {
		switch {
		case errors.Is(err, gerr.ErrSubjectNotCollected):
			return res.BadRequest("you need to add subject to your collection first")
		case errors.Is(err, ctrl.ErrInvalidInput):
			return res.BadRequest(err.Error())
		case errors.Is(err, gerr.ErrNotFound):
			return res.ErrNotFound
		}

		return errgo.Wrap(err, "failed to update episode")
	}

	return c.NoContent(http.StatusNoContent)
}

// resolveEpisodeRange returns episode IDs for TypeNormal episodes whose Sort is
// within [from, to] (inclusive).
func (h User) resolveEpisodeRange(
	ctx context.Context,
	subjectID model.SubjectID,
	rng EpisodeRange,
) ([]model.EpisodeID, error) {
	episodes, err := h.episode.List(ctx, subjectID, episode.Filter{Type: null.New(episode.TypeNormal)}, -1, 0)
	if err != nil {
		return nil, errgo.Wrap(err, "episode.List")
	}

	from, to := rng[0], rng[1]
	var ids []model.EpisodeID
	for _, ep := range episodes {
		if ep.Sort >= from && ep.Sort <= to {
			ids = append(ids, ep.ID)
		}
	}

	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: no episodes found in range [%v, %v] for subject %d",
			ctrl.ErrInvalidInput, from, to, subjectID)
	}

	// Deduplicate (should already be unique, but be safe)
	return lo.Uniq(ids), nil
}

// PutEpisodeCollection
//
//	/v0/users/-/collections/-/episodes/:episode_id
func (h User) PutEpisodeCollection(c *echo.Context) error {
	episodeID, err := req.ParseID(c.Param("episode_id"))
	if err != nil {
		return err
	}

	var r req.UpdateUserEpisodeCollection
	if err = c.Echo().JSONSerializer.Deserialize(c, &r); err != nil {
		return res.JSONError(c, err)
	}

	u := accessor.GetFromCtx(c)
	err = h.ctrl.UpdateEpisodeCollection(c.Request().Context(), u.Auth, episodeID, r.Type)
	if err != nil {
		switch {
		case errors.Is(err, gerr.ErrSubjectNotCollected):
			return res.BadRequest("you need to add subject to your collection first")
		case errors.Is(err, ctrl.ErrInvalidInput):
			return res.BadRequest(err.Error())
		case errors.Is(err, gerr.ErrNotFound):
			return res.ErrNotFound
		}

		return errgo.Wrap(err, "failed to update episode")
	}

	return c.NoContent(http.StatusNoContent)
}
