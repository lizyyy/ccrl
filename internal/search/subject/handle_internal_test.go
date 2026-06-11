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

package subject

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bangumi/server/internal/model"
	"github.com/bangumi/server/internal/pkg/null"
)

func Test_ReqFilterToMeiliFilter(t *testing.T) {
	t.Parallel()

	actual, err := filterToMeiliFilter(ReqFilter{
		Tag:         []string{"a", "b"},
		RatingCount: []string{">=100"},
		NSFW:        null.Bool{Set: true, Value: false},
	})

	require.NoError(t, err)

	require.Equal(t, [][]string{
		{`nsfw = false`},
		{`tag = "a"`},
		{`tag = "b"`},
		{`rating_count >=100`},
	}, actual)
}

func Test_hitUnmarshalMatchesPosition(t *testing.T) {
	t.Parallel()

	raw := []byte(`[
		{"id": 1, "_matchesPosition": {"name": [{"start": 0, "length": 5}]}},
		{"id": 2, "_matchesPosition": {"name": [{"start": 0, "length": 3}], "aliases": [{"start": 2, "length": 4}]}},
		{"id": 3}
	]`)

	var hits []hit
	err := json.Unmarshal(raw, &hits)
	require.NoError(t, err)
	require.Len(t, hits, 3)

	require.Equal(t, model.SubjectID(1), hits[0].ID)
	require.Equal(t, MatchesPosition{"name": {{Start: 0, Length: 5}}}, hits[0].MatchesPosition)

	require.Equal(t, model.SubjectID(2), hits[1].ID)
	require.Len(t, hits[1].MatchesPosition, 2)
	require.Contains(t, hits[1].MatchesPosition, "name")
	require.Contains(t, hits[1].MatchesPosition, "aliases")

	require.Equal(t, model.SubjectID(3), hits[2].ID)
	require.Nil(t, hits[2].MatchesPosition)
}

func Test_extractMatchedFields(t *testing.T) {
	t.Parallel()

	require.Nil(t, extractMatchedFields(nil))
	require.Nil(t, extractMatchedFields(MatchesPosition{}))

	require.Equal(t, []string{"name"}, extractMatchedFields(MatchesPosition{
		"name": {{Start: 0, Length: 5}},
	}))

	require.Equal(t, []string{"aliases", "name"}, extractMatchedFields(MatchesPosition{
		"name":    {{Start: 0, Length: 5}},
		"aliases": {{Start: 2, Length: 4}},
	}))
}
