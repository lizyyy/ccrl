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

// Package subject 提供 subject 相关的搜索功能
package subject

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/bangumi/wiki-parser-go"
	"github.com/labstack/echo/v5"
	"github.com/meilisearch/meilisearch-go"
	"github.com/samber/lo"
	"github.com/trim21/errgo"

	"github.com/bangumi/server/internal/model"
	"github.com/bangumi/server/internal/pkg/compat"
	"github.com/bangumi/server/internal/pkg/generic/slice"
	"github.com/bangumi/server/internal/pkg/null"
	"github.com/bangumi/server/internal/subject"
	"github.com/bangumi/server/internal/tag"
	"github.com/bangumi/server/web/accessor"
	"github.com/bangumi/server/web/req"
	"github.com/bangumi/server/web/res"
)

const defaultLimit = 10
const maxLimit = 20

type Req struct {
	Keyword      string    `json:"keyword"`
	Sort         string    `json:"sort"`
	Filter       ReqFilter `json:"filter"`
	MatchSummary bool      `json:"match_summary"` // 是否返回匹配摘要，默认 false
}

type ReqFilter struct { //nolint:musttag
	Type        []model.SubjectType `json:"type"`         // or
	Tag         []string            `json:"tag"`          // and
	AirDate     []string            `json:"air_date"`     // and
	Score       []string            `json:"rating"`       // and
	RatingCount []string            `json:"rating_count"` // and
	Rank        []string            `json:"rank"`         // and
	MetaTags    []string            `json:"meta_tags"`    // and

	// if NSFW subject is enabled
	NSFW null.Bool `json:"nsfw"`
}

type hit struct {
	ID              model.SubjectID     `json:"id"`
	MatchesPosition map[string][]meiliPos `json:"_matchesPosition"` //nolint:tagliatelle
}

// meiliPos 是 meilisearch _matchesPosition 中的单个命中位置.
type meiliPos struct {
	Start  int `json:"start"`
	Length int `json:"length"`
}

// MatchSummary 描述一条搜索结果在哪些字段上命中了搜索关键字.
// 仅当请求中 match_summary=true 时才会出现在响应中.
type MatchSummary struct {
	Name    []MatchPosition `json:"name,omitempty"`    // 原名中的命中位置
	Aliases []MatchPosition `json:"aliases,omitempty"` // 别名(含中文名)中的命中位置
	Tags    []string        `json:"tags,omitempty"`    // 命中的标签名称列表
	Summary bool            `json:"summary,omitempty"` // 简介中是否包含搜索关键字
}

// MatchPosition 描述单个命中位置的字符级偏移.
type MatchPosition struct {
	Start  int `json:"start"`
	Length int `json:"length"`
}

type ResponseSubject struct {
	Date          *string                   `json:"date"`
	Platform      *string                   `json:"platform"`
	Images        res.SubjectImages         `json:"images"`
	Image         string                    `json:"image"`
	Summary       string                    `json:"summary"`
	Name          string                    `json:"name"`
	NameCN        string                    `json:"name_cn"`
	Tags          []res.SubjectTag          `json:"tags"`
	Infobox       res.V0wiki                `json:"infobox"`
	Rating        res.Rating                `json:"rating"`
	Collection    res.SubjectCollectionStat `json:"collection"`
	ID            model.SubjectID           `json:"id"`
	Eps           uint32                    `json:"eps"`
	TotalEpisodes int64                     `json:"total_episodes"`
	MetaTags      []string                  `json:"meta_tags"`
	Volumes       uint32                    `json:"volumes"`
	Series        bool                      `json:"series"`
	Locked        bool                      `json:"locked"`
	NSFW          bool                      `json:"nsfw"`
	TypeID        model.SubjectType         `json:"type"`
	Redirect      model.SubjectID           `json:"-"`
	MatchSummary  *MatchSummary             `json:"match_summary,omitempty"` // 匹配摘要，仅 match_summary=true 时返回
}

//nolint:funlen
func (c *client) Handle(ctx *echo.Context) error {
	auth := accessor.GetFromCtx(ctx)
	q, err := req.GetPageQuerySoftLimit(ctx, defaultLimit, maxLimit)
	if err != nil {
		return err
	}

	var r Req
	if err = json.NewDecoder(ctx.Request().Body).Decode(&r); err != nil {
		return res.JSONError(ctx, err)
	}

	if !auth.AllowNSFW() {
		r.Filter.NSFW = null.Bool{Set: true, Value: false}
	}

	meiliFilter, err := filterToMeiliFilter(r.Filter)
	if err != nil {
		return err
	}

	result, err := c.doSearch(r.Keyword, meiliFilter, r.Sort, q.Limit, q.Offset, r.MatchSummary)
	if err != nil {
		return errgo.Wrap(err, "search")
	}

	var hits []hit
	if err = json.Unmarshal(result.Hits, &hits); err != nil {
		return errgo.Wrap(err, "json.Unmarshal")
	}
	ids := slice.Map(hits, func(h hit) model.SubjectID { return h.ID })

	// 当请求 match_summary 时，预先构建每个 hit 的 meilisearch 命中摘要
	var hitMatchMap map[model.SubjectID]MatchSummary
	if r.MatchSummary {
		hitMatchMap = make(map[model.SubjectID]MatchSummary, len(hits))
		for _, h := range hits {
			hitMatchMap[h.ID] = extractMeiliMatchSummary(h)
		}
	}

	subjects, err := c.repo.GetByIDs(ctx.Request().Context(), ids, subject.Filter{})
	if err != nil {
		return errgo.Wrap(err, "subjectRepo.GetByIDs")
	}

	var data = make([]ResponseSubject, 0, len(subjects))
	for _, id := range ids {
		s, ok := subjects[id]
		if !ok {
			continue
		}
		var metaTags []tag.Tag

		for _, t := range strings.Split(s.MetaTags, " ") {
			if t == "" {
				continue
			}
			metaTags = append(metaTags, tag.Tag{Name: t, Count: 1})
		}

		rs := toResponseSubject(s, metaTags)

		if r.MatchSummary {
			ms := hitMatchMap[id]
			supplementMatchSummary(&ms, s, r.Keyword)
			rs.MatchSummary = &ms
		}

		data = append(data, rs)
	}

	return ctx.JSON(http.StatusOK, res.Paged{
		Data:   data,
		Total:  result.EstimatedTotalHits,
		Limit:  q.Limit,
		Offset: q.Offset,
	})
}

var intFilterPattern = regexp.MustCompile(`^(?:>|<|>=|<=|=) *\d+$`)
var floatFilterPattern = regexp.MustCompile(`^(?:>|<|>=|<=|=) *\d+(?:\.\d+)?$`)

func (c *client) doSearch(
	words string,
	filter [][]string,
	sort string,
	limit, offset int,
	matchSummary bool,
) (*meiliSearchResponse, error) {
	if limit == 0 {
		limit = 10
	} else if limit > 50 {
		limit = 50
	}

	var sortOpt []string
	switch sort {
	case "", "match":
	case "score":
		sortOpt = []string{"score:desc"}
	case "heat":
		sortOpt = []string{"heat:desc"}
	case "rank":
		sortOpt = []string{"rank:asc"}
	default:
		return nil, res.BadRequest("sort not supported")
	}

	raw, err := c.index.SearchRaw(words, &meilisearch.SearchRequest{
		Offset:              int64(offset),
		Limit:               int64(limit),
		Filter:              filter,
		Sort:                sortOpt,
		ShowMatchesPosition: matchSummary,
	})
	if err != nil {
		return nil, errgo.Wrap(err, "meilisearch search")
	}

	var r meiliSearchResponse
	if err := json.Unmarshal(*raw, &r); err != nil {
		return nil, errgo.Wrap(err, "json.Unmarshal")
	}

	return &r, nil
}

type meiliSearchResponse struct {
	Hits               json.RawMessage `json:"hits"`
	EstimatedTotalHits int64           `json:"estimatedTotalHits"` //nolint:tagliatelle
}

func filterToMeiliFilter(req ReqFilter) ([][]string, error) {
	var filter = make([][]string, 0, 6+len(req.Tag))

	// OR

	if len(req.AirDate) != 0 {
		dateFilters, err := parseDateFilter(req.AirDate)
		if err != nil {
			return nil, err
		}
		filter = append(filter, dateFilters...)
	}

	if len(req.Type) != 0 {
		filter = append(filter, slice.Map(req.Type, func(s model.SubjectType) string {
			return fmt.Sprintf("type = %d", s)
		}))
	}

	if req.NSFW.Set {
		if !req.NSFW.Value {
			filter = append(filter, []string{fmt.Sprintf("nsfw = %t", req.NSFW.Value)})
		}
	}

	for _, t := range req.MetaTags {
		filter = append(filter, []string{"meta_tag = " + strconv.Quote(t)})
	}

	// AND

	for _, t := range req.Tag {
		filter = append(filter, []string{"tag = " + strconv.Quote(t)})
	}

	for _, s := range req.Rank {
		if !intFilterPattern.MatchString(s) {
			return nil, res.BadRequest(fmt.Sprintf(
				`invalid rank filter: %q, should be in the format of "^(>|<|>=|<=|=) *\d+$"`, s))
		}
		filter = append(filter, []string{"rank " + s})
	}

	for _, s := range req.Score {
		if !floatFilterPattern.MatchString(s) {
			return nil, res.BadRequest(fmt.Sprintf(
				`invalid score filter: %q, should be in the format of "^(>|<|>=|<=|=) *\d+(\.\d)?$"`, s))
		}

		filter = append(filter, []string{"score " + s})
	}

	for _, s := range req.RatingCount {
		if !intFilterPattern.MatchString(s) {
			return nil, res.BadRequest(fmt.Sprintf(
				`invalid rating_count filter: %q, should be in the format of "^(>|<|>=|<=|=) *\d+$"`, s))
		}
		filter = append(filter, []string{"rating_count " + s})
	}

	return filter, nil
}

// parse date filter like `<2020-01-20`, `>=2020-01-23`.
func parseDateFilter(filters []string) ([][]string, error) {
	var result = make([][]string, 0, len(filters))

	for _, s := range filters {
		switch {
		case strings.HasPrefix(s, ">="):
			if v, ok := parseDateValOk(s[2:]); ok {
				result = append(result, []string{fmt.Sprintf("date >= %d", v)})
			} else {
				return nil, res.BadRequest(fmt.Sprintf(
					`invalid date filter: %q, date should be in the format of ">= YYYY-MM-DD"`, s))
			}
		case strings.HasPrefix(s, ">"):
			if v, ok := parseDateValOk(s[1:]); ok {
				result = append(result, []string{fmt.Sprintf("date > %d", v)})
			} else {
				return nil, res.BadRequest(fmt.Sprintf(
					`invalid date filter: %q, date should be in the format of "> YYYY-MM-DD"`, s))
			}
		case strings.HasPrefix(s, "<="):
			if v, ok := parseDateValOk(s[2:]); ok {
				result = append(result, []string{fmt.Sprintf("date <= %d", v)})
			} else {
				return nil, res.BadRequest(fmt.Sprintf(
					`invalid date filter: %q, date should be in the format of "<= YYYY-MM-DD"`, s))
			}
		case strings.HasPrefix(s, "<"):
			if v, ok := parseDateValOk(s[1:]); ok {
				result = append(result, []string{fmt.Sprintf("date < %d", v)})
			} else {
				return nil, res.BadRequest(fmt.Sprintf(
					`invalid date filter: %q, date should be in the format of "< YYYY-MM-DD"`, s))
			}
		default:
			if v, ok := parseDateValOk(s); ok {
				result = append(result, []string{fmt.Sprintf("date = %d", v)})
			} else {
				return nil, res.BadRequest(fmt.Sprintf(
					`invalid date filter: %q, date should be in the format of "YYYY-MM-DD"`, s))
			}
		}
	}

	return result, nil
}

func parseDateValOk(date string) (int, bool) {
	if len(date) < 10 {
		return 0, false
	}

	// 2008-10-05 format
	if !isDigitsOnly(date[:4]) ||
		date[4] != '-' || !isDigitsOnly(date[5:7]) ||
		date[7] != '-' || !isDigitsOnly(date[8:10]) {
		return 0, false
	}

	v, err := strconv.Atoi(date[:4])
	if err != nil {
		return 0, false
	}
	val := v * 10000

	v, err = strconv.Atoi(date[5:7])
	if err != nil {
		return 0, false
	}
	val += v * 100

	v, err = strconv.Atoi(date[8:10])
	if err != nil {
		return 0, false
	}
	val += v

	return val, true
}

func isDigitsOnly(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// extractMeiliMatchSummary 从 meilisearch 的 _matchesPosition 提取 name/aliases 命中位置.
func extractMeiliMatchSummary(h hit) MatchSummary {
	var ms MatchSummary
	for field, positions := range h.MatchesPosition {
		mp := make([]MatchPosition, len(positions))
		for i, p := range positions {
			mp[i] = MatchPosition{Start: p.Start, Length: p.Length}
		}
		switch field {
		case "name":
			ms.Name = mp
		case "aliases":
			ms.Aliases = mp
		}
	}
	return ms
}

// supplementMatchSummary 在 Go 侧对 tags 和 summary 做关键字匹配，
// 补充 meilisearch 无法提供的命中信息(tag 和 summary 非 searchable 字段).
func supplementMatchSummary(ms *MatchSummary, s model.Subject, keyword string) {
	if keyword == "" {
		return
	}
	kw := strings.ToLower(keyword)

	for _, t := range s.Tags {
		if strings.Contains(strings.ToLower(t.Name), kw) {
			ms.Tags = append(ms.Tags, t.Name)
		}
	}

	if s.Summary != "" && strings.Contains(strings.ToLower(s.Summary), kw) {
		ms.Summary = true
	}
}

func toResponseSubject(s model.Subject, metaTags []tag.Tag) ResponseSubject {
	images := res.SubjectImage(s.Image)
	return ResponseSubject{
		ID:            s.ID,
		Image:         images.Large,
		Images:        images,
		Summary:       s.Summary,
		Name:          s.Name,
		Platform:      res.PlatformString(s),
		NameCN:        s.NameCN,
		Date:          null.NilString(s.Date),
		Infobox:       compat.V0Wiki(wiki.ParseOmitError(s.Infobox).NonZero()),
		Volumes:       s.Volumes,
		TotalEpisodes: int64(s.Eps),
		Redirect:      s.Redirect,
		Eps:           s.Eps,
		MetaTags: lo.Map(metaTags, func(item tag.Tag, index int) string {
			return item.Name
		}),
		Tags: slice.Map(s.Tags, func(tag model.Tag) res.SubjectTag {
			return res.SubjectTag{
				Name:      tag.Name,
				Count:     tag.Count,
				TotalCont: tag.TotalCount,
			}
		}),
		Collection: res.SubjectCollectionStat{
			OnHold:  s.OnHold,
			Wish:    s.Wish,
			Dropped: s.Dropped,
			Collect: s.Collect,
			Doing:   s.Doing,
		},
		TypeID: s.TypeID,
		Series: s.Series,
		Locked: s.Locked(),
		NSFW:   s.NSFW,
		Rating: res.Rating{
			Rank:  s.Rating.Rank,
			Total: s.Rating.Total,
			Count: res.Count{
				Field1:  s.Rating.Count.Field1,
				Field2:  s.Rating.Count.Field2,
				Field3:  s.Rating.Count.Field3,
				Field4:  s.Rating.Count.Field4,
				Field5:  s.Rating.Count.Field5,
				Field6:  s.Rating.Count.Field6,
				Field7:  s.Rating.Count.Field7,
				Field8:  s.Rating.Count.Field8,
				Field9:  s.Rating.Count.Field9,
				Field10: s.Rating.Count.Field10,
			},
			Score: s.Rating.Score,
		},
	}
}
