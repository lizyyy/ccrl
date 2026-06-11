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

func Test_extractMeiliMatchSummary(t *testing.T) {
	t.Parallel()

	// 同时命中 name 和 aliases
	h := hit{
		ID: 1,
		MatchesPosition: map[string][]meiliPos{
			"name":    {{Start: 0, Length: 6}},
			"aliases": {{Start: 0, Length: 3}, {Start: 10, Length: 3}},
		},
	}
	ms := extractMeiliMatchSummary(h)
	require.Len(t, ms.Name, 1)
	require.Equal(t, 0, ms.Name[0].Start)
	require.Equal(t, 6, ms.Name[0].Length)
	require.Len(t, ms.Aliases, 2)
	require.Equal(t, 10, ms.Aliases[1].Start)
	require.Empty(t, ms.Tags)
	require.False(t, ms.Summary)

	// 无命中
	h2 := hit{ID: 2}
	ms2 := extractMeiliMatchSummary(h2)
	require.Empty(t, ms2.Name)
	require.Empty(t, ms2.Aliases)

	// 仅 name 命中
	h3 := hit{
		ID:              3,
		MatchesPosition: map[string][]meiliPos{"name": {{Start: 2, Length: 4}}},
	}
	ms3 := extractMeiliMatchSummary(h3)
	require.Len(t, ms3.Name, 1)
	require.Empty(t, ms3.Aliases)

	// 未知字段被忽略
	h4 := hit{
		ID:              4,
		MatchesPosition: map[string][]meiliPos{"unknown_field": {{Start: 0, Length: 1}}},
	}
	ms4 := extractMeiliMatchSummary(h4)
	require.Empty(t, ms4.Name)
	require.Empty(t, ms4.Aliases)
}

func Test_supplementMatchSummary(t *testing.T) {
	t.Parallel()

	s := model.Subject{
		Summary: "This is a story about adventure and friendship",
		Tags: []model.Tag{
			{Name: "冒险", Count: 100},
			{Name: "科幻", Count: 50},
			{Name: "Adventure", Count: 30},
		},
	}

	// keyword 匹配 tag（大小写不敏感）和 summary
	ms := MatchSummary{}
	supplementMatchSummary(&ms, s, "adventure")
	require.Contains(t, ms.Tags, "Adventure")
	require.Len(t, ms.Tags, 1)
	require.True(t, ms.Summary)

	// 仅 summary 命中
	ms2 := MatchSummary{}
	supplementMatchSummary(&ms2, s, "friendship")
	require.Empty(t, ms2.Tags)
	require.True(t, ms2.Summary)

	// 无命中
	ms3 := MatchSummary{}
	supplementMatchSummary(&ms3, s, "zzzzz")
	require.Empty(t, ms3.Tags)
	require.False(t, ms3.Summary)

	// 空 keyword 是 no-op
	ms4 := MatchSummary{}
	supplementMatchSummary(&ms4, s, "")
	require.Empty(t, ms4.Tags)
	require.False(t, ms4.Summary)

	// 中文关键字匹配
	s2 := model.Subject{
		Summary: "这是一个关于银魂的故事",
		Tags:    []model.Tag{{Name: "银魂", Count: 200}, {Name: "搞笑", Count: 100}},
	}
	ms5 := MatchSummary{}
	supplementMatchSummary(&ms5, s2, "银魂")
	require.Contains(t, ms5.Tags, "银魂")
	require.Len(t, ms5.Tags, 1)
	require.True(t, ms5.Summary)

	// 保留已有的 meilisearch 命中信息
	ms6 := MatchSummary{
		Name:    []MatchPosition{{Start: 0, Length: 6}},
		Aliases: []MatchPosition{{Start: 0, Length: 3}},
	}
	supplementMatchSummary(&ms6, s2, "银魂")
	require.Len(t, ms6.Name, 1)
	require.Len(t, ms6.Aliases, 1)
	require.Contains(t, ms6.Tags, "银魂")
	require.True(t, ms6.Summary)
}
