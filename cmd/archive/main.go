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

//nolint:forbidigo,funlen
package archive

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/samber/lo"
	"github.com/spf13/cobra"
	"github.com/trim21/errgo"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/bangumi/server/config"
	"github.com/bangumi/server/dal"
	"github.com/bangumi/server/dal/dao"
	"github.com/bangumi/server/dal/query"
	"github.com/bangumi/server/internal/episode"
	"github.com/bangumi/server/internal/model"
	"github.com/bangumi/server/internal/pkg/driver"
	"github.com/bangumi/server/internal/pkg/logger"
	subjectDto "github.com/bangumi/server/internal/subject"
)

const defaultStep = 50
const batchIDSize = 500

var out string
var since uint32

var Command = &cobra.Command{
	Use:   "archive",
	Short: "create a wiki dump",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := mysql.SetLogger(logger.Std()); err != nil {
			return errgo.Wrap(err, "can't replace mysql driver's errLog")
		}

		fmt.Println("dumping data with args:", args)

		start(out, since)

		return nil
	},
}

func init() {
	Command.Flags().StringVar(&out, "out", "archive.zip", "zip file output location")
	Command.Flags().Uint32Var(&since, "since", 0,
		"only export records updated after this unix timestamp (incremental mode)")
}

var ctx = context.Background() //nolint:gochecknoglobals

var maxSubjectID model.SubjectID     //nolint:gochecknoglobals
var maxCharacterID model.CharacterID //nolint:gochecknoglobals
var maxPersonID model.PersonID       //nolint:gochecknoglobals

// Manifest describes the export metadata written into the zip as manifest.json.
type Manifest struct {
	Mode       string `json:"mode"`
	Since      uint32 `json:"since,omitempty"`
	ExportedAt uint32 `json:"exported_at"`
}

func writeManifest(w io.Writer, mode string, since, exportedAt uint32) {
	encode(w, Manifest{Mode: mode, Since: since, ExportedAt: exportedAt})
}

func start(out string, since uint32) {
	var q *query.Query
	err := fx.New(
		fx.NopLogger,
		fx.Provide(
			driver.NewMysqlDriver, dal.NewGormDB,

			config.NewAppConfig, logger.Copy,

			query.Use,
		),

		fx.Populate(&q),
	).Err()

	if err != nil {
		logger.Err(err, "failed to fill deps")
	}

	getMaxID(q)

	exportedAt := uint32(time.Now().Unix())

	abs, err := filepath.Abs(out)
	if err != nil {
		logger.Fatal("failed to get output file full path", zap.Error(err))
	}

	fmt.Println(abs)

	f, err := os.Create(abs)
	if err != nil {
		panic(err)
	}

	defer func(f *os.File) {
		err := f.Close()
		if err != nil {
			logger.Err(err, "failed to close of tile")
		}
	}(f)

	z := zip.NewWriter(f)
	defer func(z *zip.Writer) {
		err := z.Close()
		if err != nil {
			logger.Err(err, "failed to close zip writter")
		}
	}(z)

	// Write manifest as the first zip entry.
	manifestW, err := z.Create("manifest.json")
	if err != nil {
		panic(err)
	}

	incremental := since > 0
	if incremental {
		writeManifest(manifestW, "incremental", since, exportedAt)
	} else {
		writeManifest(manifestW, "full", 0, exportedAt)
	}

	// Collect changed entity IDs for incremental relation filtering.
	var changedSubjectIDs []model.SubjectID
	var changedPersonIDs []model.PersonID
	var changedCharacterIDs []model.CharacterID

	if incremental {
		changedSubjectIDs = collectChangedSubjectIDs(q, since)
		changedPersonIDs = collectChangedPersonIDs(q, since)
		changedCharacterIDs = collectChangedCharacterIDs(q, since)
	}

	type exportTask struct {
		FileName string
		Fn       func(q *query.Query, w io.Writer)
	}

	tasks := []exportTask{
		{FileName: "subject.jsonlines", Fn: func(q *query.Query, w io.Writer) {
			exportSubjects(q, w, since)
		}},
		{FileName: "person.jsonlines", Fn: func(q *query.Query, w io.Writer) {
			exportPersons(q, w, since)
		}},
		{FileName: "character.jsonlines", Fn: func(q *query.Query, w io.Writer) {
			exportCharacters(q, w, since)
		}},
		{FileName: "episode.jsonlines", Fn: func(q *query.Query, w io.Writer) {
			exportEpisodes(q, w, since)
		}},
		{FileName: "subject-relations.jsonlines", Fn: func(q *query.Query, w io.Writer) {
			exportSubjectRelations(q, w, changedSubjectIDs)
		}},
		{FileName: "subject-persons.jsonlines", Fn: func(q *query.Query, w io.Writer) {
			exportSubjectPersonRelations(q, w, changedSubjectIDs, changedPersonIDs)
		}},
		{FileName: "subject-characters.jsonlines", Fn: func(q *query.Query, w io.Writer) {
			exportSubjectCharacterRelations(q, w, changedSubjectIDs, changedCharacterIDs)
		}},
		{FileName: "person-characters.jsonlines", Fn: func(q *query.Query, w io.Writer) {
			exportPersonCharacterRelations(q, w, changedPersonIDs)
		}},
		{FileName: "person-relations.jsonlines", Fn: func(q *query.Query, w io.Writer) {
			exportPersonRelations(q, w, changedPersonIDs)
		}},
	}

	for _, s := range tasks {
		w, err := z.Create(s.FileName)
		if err != nil {
			panic(err)
		}

		s.Fn(q, w)
	}

	fmt.Println("finish exporting")
}

func getMaxID(q *query.Query) {
	lastSubject, err := q.WithContext(ctx).Subject.Order(q.Subject.ID.Desc()).Take()
	if err != nil {
		panic(err)
	}
	maxSubjectID = lastSubject.ID

	lastCharacter, err := q.WithContext(ctx).Character.Order(q.Character.ID.Desc()).Take()
	if err != nil {
		panic(err)
	}
	maxCharacterID = lastCharacter.ID

	lastPerson, err := q.WithContext(ctx).Person.Order(q.Person.ID.Desc()).Take()
	if err != nil {
		panic(err)
	}
	maxPersonID = lastPerson.ID
}

// collectChanged*IDs queries entity tables for rows updated since the given timestamp.

func collectChangedSubjectIDs(q *query.Query, since uint32) []model.SubjectID {
	rows, err := q.WithContext(ctx).Subject.
		Select(q.Subject.ID).
		Where(q.Subject.Dateline.Gte(since), q.Subject.Ban.Eq(0)).Find()
	if err != nil {
		panic(err)
	}

	ids := make([]model.SubjectID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}

	return ids
}

func collectChangedPersonIDs(q *query.Query, since uint32) []model.PersonID {
	rows, err := q.WithContext(ctx).Person.
		Select(q.Person.ID).
		Where(q.Person.Lastpost.Gte(since)).Find()
	if err != nil {
		panic(err)
	}

	ids := make([]model.PersonID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}

	return ids
}

func collectChangedCharacterIDs(q *query.Query, since uint32) []model.CharacterID {
	rows, err := q.WithContext(ctx).Character.
		Select(q.Character.ID).
		Where(q.Character.Lastpost.Gte(since)).Find()
	if err != nil {
		panic(err)
	}

	ids := make([]model.CharacterID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}

	return ids
}

// batchIDs splits a slice of IDs into batches of at most batchIDSize.
func batchIDs[T ~uint32](ids []T) [][]T {
	if len(ids) == 0 {
		return nil
	}

	var batches [][]T

	for i := 0; i < len(ids); i += batchIDSize {
		end := i + batchIDSize
		if end > len(ids) {
			end = len(ids)
		}

		batches = append(batches, ids[i:end])
	}

	return batches
}

// queryWithChangedIDs runs a query filtered to the given IDs (batched via IN clauses)
// and feeds each result row to writeFn. This is used by incremental relation exports
// that need to filter by a single ID column.
func queryWithChangedIDs[T any, ID ~uint32](
	ids []ID,
	queryFn func(batch []ID) ([]*T, error),
	writeFn func(*T),
) {
	for _, batch := range batchIDs(ids) {
		rows, err := queryFn(batch)
		if err != nil {
			panic(err)
		}

		for _, r := range rows {
			writeFn(r)
		}
	}
}

type Score struct {
	Field1  uint32 `json:"1"`
	Field2  uint32 `json:"2"`
	Field3  uint32 `json:"3"`
	Field4  uint32 `json:"4"`
	Field5  uint32 `json:"5"`
	Field6  uint32 `json:"6"`
	Field7  uint32 `json:"7"`
	Field8  uint32 `json:"8"`
	Field9  uint32 `json:"9"`
	Field10 uint32 `json:"10"`
}

type Favorite struct {
	Wish    uint32 `json:"wish"`
	Done    uint32 `json:"done"`
	Doing   uint32 `json:"doing"`
	OnHold  uint32 `json:"on_hold"`
	Dropped uint32 `json:"dropped"`
}

type Subject struct {
	ID       model.SubjectID   `json:"id"`
	Type     model.SubjectType `json:"type"`
	Name     string            `json:"name"`
	NameCN   string            `json:"name_cn"`
	Infobox  string            `json:"infobox"`
	Platform uint16            `json:"platform"`
	Summary  string            `json:"summary"`
	Nsfw     bool              `json:"nsfw"`

	Tags         []Tag    `json:"tags"`
	MetaTags     []string `json:"meta_tags"`
	Score        float64  `json:"score"`
	ScoreDetails Score    `json:"score_details"`
	Rank         uint32   `json:"rank"`
	Date         string   `json:"date"`
	Favorite     Favorite `json:"favorite"`

	Series bool `json:"series"`
}

type Tag struct {
	Name  string `json:"name"`
	Count uint   `json:"count"`
}

func exportSubjects(q *query.Query, w io.Writer, since uint32) {
	for i := model.SubjectID(0); i < maxSubjectID; i += defaultStep {
		var subjects []*dao.Subject

		var err error

		if since > 0 {
			subjects, err = q.WithContext(ctx).Subject.Preload(q.Subject.Fields).
				Where(
					q.Subject.ID.Gt(i), q.Subject.ID.Lte(i+defaultStep),
					q.Subject.Ban.Eq(0),
					q.Subject.Dateline.Gte(since),
				).Find()
		} else {
			subjects, err = q.WithContext(ctx).Subject.Preload(q.Subject.Fields).
				Where(q.Subject.ID.Gt(i), q.Subject.ID.Lte(i+defaultStep), q.Subject.Ban.Eq(0)).Find()
		}

		if err != nil {
			panic(err)
		}

		for _, subject := range subjects {
			tags, err := subjectDto.ParseTags(subject.Fields.Tags)
			if err != nil {
				tags = []model.Tag{}
			}

			sort.Slice(tags, func(i, j int) bool {
				return tags[i].Count >= tags[j].Count
			})

			tags = lo.Filter(lo.Slice(tags, 0, 11), func(item model.Tag, index int) bool { //nolint:mnd
				return utf8.RuneCountInString(item.Name) < 10 || item.Count >= 10
			})

			encodedTags := lo.Map(tags, func(item model.Tag, index int) Tag {
				return Tag{
					Name:  item.Name,
					Count: item.Count,
				}
			})

			f := subject.Fields
			var total = f.Rate1 + f.Rate2 + f.Rate3 + f.Rate4 + f.Rate5 + f.Rate6 + f.Rate7 + f.Rate8 + f.Rate9 + f.Rate10
			var score float64
			if total != 0 {
				score = float64(1*f.Rate1+2*f.Rate2+3*f.Rate3+4*f.Rate4+5*f.Rate5+
					6*f.Rate6+7*f.Rate7+8*f.Rate8+9*f.Rate9+10*f.Rate10) / float64(total)
			}

			encodedDate := ""
			if !subject.Fields.Date.IsZero() {
				encodedDate = subject.Fields.Date.Format("2006-01-02")
			}

			var metaTags = []string{}

			for _, v := range strings.Split(subject.FieldMetaTags, " ") {
				v = strings.TrimSpace(v)
				if v == "" {
					continue
				}

				metaTags = append(metaTags, v)
			}

			encode(w, buildSubjectArchiveRecord(subject, encodedTags, metaTags, encodedDate, score))
		}
	}
}

func buildSubjectArchiveRecord(
	subject *dao.Subject,
	tags []Tag,
	metaTags []string,
	encodedDate string,
	score float64,
) Subject {
	return Subject{
		ID:       subject.ID,
		Type:     subject.TypeID,
		Name:     string(subject.Name),
		NameCN:   string(subject.NameCN),
		Infobox:  string(subject.Infobox),
		Platform: subject.Platform,
		Summary:  subject.Summary,
		Nsfw:     subject.Nsfw,
		Rank:     subject.Fields.Rank,
		Tags:     tags,
		MetaTags: metaTags,
		Score:    math.Round(score*10) / 10,
		ScoreDetails: Score{
			Field1:  subject.Fields.Rate1,
			Field2:  subject.Fields.Rate2,
			Field3:  subject.Fields.Rate3,
			Field4:  subject.Fields.Rate4,
			Field5:  subject.Fields.Rate5,
			Field6:  subject.Fields.Rate6,
			Field7:  subject.Fields.Rate7,
			Field8:  subject.Fields.Rate8,
			Field9:  subject.Fields.Rate9,
			Field10: subject.Fields.Rate10,
		},
		Date:   encodedDate,
		Series: subject.Series,
		Favorite: Favorite{
			Wish:    subject.Wish,
			Done:    subject.Done,
			Doing:   subject.Doing,
			OnHold:  subject.OnHold,
			Dropped: subject.Dropped,
		},
	}
}

type Person struct {
	ID       model.PersonID `json:"id"`
	Name     string         `json:"name"`
	Type     uint8          `json:"type"`
	Career   []string       `json:"career"`
	Infobox  string         `json:"infobox"`
	Summary  string         `json:"summary"`
	Comments uint32         `json:"comments"`
	Collects uint32         `json:"collects"`
}

func exportPersons(q *query.Query, w io.Writer, since uint32) {
	for i := model.PersonID(0); i < maxPersonID; i += defaultStep {
		var persons []*dao.Person

		var err error

		if since > 0 {
			persons, err = q.WithContext(context.Background()).Person.
				Where(
					q.Person.ID.Gt(i), q.Person.ID.Lte(i+defaultStep),
					q.Person.Lastpost.Gte(since),
				).Find()
		} else {
			persons, err = q.WithContext(context.Background()).Person.
				Where(q.Person.ID.Gt(i), q.Person.ID.Lte(i+defaultStep)).Find()
		}

		if err != nil {
			panic(err)
		}

		for _, p := range persons {
			encode(w, buildPersonArchiveRecord(p))
		}
	}
}

func buildPersonArchiveRecord(p *dao.Person) Person {
	return Person{
		ID:       p.ID,
		Name:     string(p.Name),
		Type:     p.Type,
		Career:   careers(p),
		Infobox:  string(p.Infobox),
		Summary:  p.Summary,
		Comments: p.Comment,
		Collects: p.Collects,
	}
}

func careers(p *dao.Person) []string {
	s := make([]string, 0, 7)

	if p.Writer {
		s = append(s, "writer")
	}

	if p.Producer {
		s = append(s, "producer")
	}

	if p.Mangaka {
		s = append(s, "mangaka")
	}

	if p.Artist {
		s = append(s, "artist")
	}

	if p.Seiyu {
		s = append(s, "seiyu")
	}

	if p.Illustrator {
		s = append(s, "illustrator")
	}

	if p.Actor {
		s = append(s, "actor")
	}

	return s
}

type Character struct {
	ID       model.CharacterID `json:"id"`
	Role     uint8             `json:"role"`
	Name     string            `json:"name"`
	Infobox  string            `json:"infobox"`
	Summary  string            `json:"summary"`
	Comments uint32            `json:"comments"`
	Collects uint32            `json:"collects"`
}

func exportCharacters(q *query.Query, w io.Writer, since uint32) {
	for i := model.CharacterID(0); i < maxCharacterID; i += defaultStep {
		var characters []*dao.Character

		var err error

		if since > 0 {
			characters, err = q.WithContext(context.Background()).Character.
				Where(
					q.Character.ID.Gt(i), q.Character.ID.Lte(i+defaultStep),
					q.Character.Lastpost.Gte(since),
				).Find()
		} else {
			characters, err = q.WithContext(context.Background()).Character.
				Where(q.Character.ID.Gt(i), q.Character.ID.Lte(i+defaultStep)).Find()
		}

		if err != nil {
			panic(err)
		}

		for _, c := range characters {
			encode(w, buildCharacterArchiveRecord(c))
		}
	}
}

func buildCharacterArchiveRecord(c *dao.Character) Character {
	return Character{
		ID:       c.ID,
		Name:     string(c.Name),
		Role:     c.Role,
		Infobox:  string(c.Infobox),
		Summary:  c.Summary,
		Comments: c.Comment,
		Collects: c.Collects,
	}
}

type Episode struct {
	ID          model.EpisodeID `json:"id"`
	Name        string          `json:"name"`
	NameCn      string          `json:"name_cn"`
	Description string          `json:"description"`
	AirDate     string          `json:"airdate"`
	Disc        uint8           `json:"disc"`
	Duration    string          `json:"duration"`
	SubjectID   model.SubjectID `json:"subject_id"`
	Sort        float32         `json:"sort"`
	Type        episode.Type    `json:"type"`
}

func exportEpisodes(q *query.Query, w io.Writer, since uint32) {
	lastEpisode, err := q.WithContext(ctx).Episode.Order(q.Episode.ID.Desc()).Take()
	if err != nil {
		panic(err)
	}

	for i := model.EpisodeID(0); i < lastEpisode.ID; i += defaultStep {
		var episodes []*dao.Episode

		var err error

		if since > 0 {
			episodes, err = q.WithContext(context.Background()).Episode.
				Where(
					q.Episode.ID.Gt(i), q.Episode.ID.Lte(i+defaultStep),
					q.Episode.Ban.Eq(0),
					q.Episode.Lastpost.Gte(since),
				).Find()
		} else {
			episodes, err = q.WithContext(context.Background()).Episode.
				Where(q.Episode.ID.Gt(i), q.Episode.ID.Lte(i+defaultStep), q.Episode.Ban.Eq(0)).Find()
		}

		if err != nil {
			panic(err)
		}

		for _, e := range episodes {
			encode(w, Episode{
				ID:          e.ID,
				Name:        e.Name,
				NameCn:      e.NameCn,
				Sort:        e.Sort,
				SubjectID:   e.SubjectID,
				Duration:    e.Duration,
				Description: e.Desc,
				Type:        e.Type,
				AirDate:     e.Airdate,
				Disc:        e.Disc,
			})
		}
	}
}

type SubjectRelation struct {
	SubjectID        model.SubjectID `json:"subject_id"`
	RelationType     uint16          `json:"relation_type"`
	RelatedSubjectID model.SubjectID `json:"related_subject_id"`
	Order            uint16          `json:"order"`
}

func exportSubjectRelations(q *query.Query, w io.Writer, changedSubjectIDs []model.SubjectID) {
	if len(changedSubjectIDs) > 0 {
		// Incremental: query only relations for changed subjects via IN clause.
		queryWithChangedIDs(changedSubjectIDs,
			func(batch []model.SubjectID) ([]*dao.SubjectRelation, error) {
				return q.WithContext(ctx).SubjectRelation.
					Order(q.SubjectRelation.SubjectID, q.SubjectRelation.SubjectID).
					Where(q.SubjectRelation.SubjectID.In(batch...)).Find()
			},
			func(rel *dao.SubjectRelation) {
				encode(w, SubjectRelation{
					SubjectID:        rel.SubjectID,
					RelationType:     rel.RelationType,
					RelatedSubjectID: rel.RelatedSubjectID,
					Order:            rel.Order,
				})
			},
		)

		return
	}

	// Full mode: iterate all subject ID ranges (unchanged behavior).
	for i := model.SubjectID(0); i < maxSubjectID; i += defaultStep {
		relations, err := q.WithContext(context.Background()).SubjectRelation.
			Order(q.SubjectRelation.SubjectID, q.SubjectRelation.SubjectID).
			Where(q.SubjectRelation.SubjectID.Gt(i), q.SubjectRelation.SubjectID.Lte(i+defaultStep)).Find()
		if err != nil {
			panic(err)
		}

		for _, rel := range relations {
			encode(w, SubjectRelation{
				SubjectID:        rel.SubjectID,
				RelationType:     rel.RelationType,
				RelatedSubjectID: rel.RelatedSubjectID,
				Order:            rel.Order,
			})
		}
	}
}

type SubjectPerson struct {
	PersonID  model.PersonID  `json:"person_id"`
	SubjectID model.SubjectID `json:"subject_id"`
	Position  uint16          `json:"position"`
	AppearEps string          `json:"appear_eps"`
}

func exportSubjectPersonRelations(
	q *query.Query, w io.Writer,
	changedSubjectIDs []model.SubjectID,
	changedPersonIDs []model.PersonID,
) {
	if len(changedSubjectIDs) > 0 || len(changedPersonIDs) > 0 {
		// Incremental: use OR to match either changed subjects or changed persons.
		for _, sBatch := range batchIDs(changedSubjectIDs) {
			rows, err := q.WithContext(ctx).PersonSubjects.
				Order(q.PersonSubjects.SubjectID, q.PersonSubjects.PersonID).
				Where(q.PersonSubjects.SubjectID.In(sBatch...)).
				Or(q.PersonSubjects.PersonID.In(changedPersonIDs...)).
				Find()
			if err != nil {
				panic(err)
			}

			for _, rel := range rows {
				encode(w, SubjectPerson{
					PersonID:  rel.PersonID,
					SubjectID: rel.SubjectID,
					Position:  rel.PrsnPosition,
					AppearEps: rel.PrsnAppearEps,
				})
			}
		}

		// Also export relations where the person changed but the subject did not
		// (these are missed by the subject-ID batch loop above).
		changedSubSet := toSet(changedSubjectIDs)

		for _, pBatch := range batchIDs(changedPersonIDs) {
			rows, err := q.WithContext(ctx).PersonSubjects.
				Order(q.PersonSubjects.SubjectID, q.PersonSubjects.PersonID).
				Where(q.PersonSubjects.PersonID.In(pBatch...)).Find()
			if err != nil {
				panic(err)
			}

			for _, rel := range rows {
				if _, ok := changedSubSet[rel.SubjectID]; ok {
					continue // already emitted in the subject-ID pass
				}

				encode(w, SubjectPerson{
					PersonID:  rel.PersonID,
					SubjectID: rel.SubjectID,
					Position:  rel.PrsnPosition,
					AppearEps: rel.PrsnAppearEps,
				})
			}
		}

		return
	}

	// Full mode: iterate all subject ID ranges.
	for i := model.SubjectID(0); i < maxSubjectID; i += defaultStep {
		relations, err := q.WithContext(context.Background()).PersonSubjects.
			Order(q.PersonSubjects.SubjectID, q.PersonSubjects.PersonID).
			Where(q.PersonSubjects.SubjectID.Gt(i), q.PersonSubjects.SubjectID.Lte(i+defaultStep)).Find()
		if err != nil {
			panic(err)
		}

		for _, rel := range relations {
			encode(w, SubjectPerson{
				PersonID:  rel.PersonID,
				SubjectID: rel.SubjectID,
				Position:  rel.PrsnPosition,
				AppearEps: rel.PrsnAppearEps,
			})
		}
	}
}

// toSet converts a slice of uint32 IDs into a set for O(1) membership checks.
func toSet[T ~uint32](ids []T) map[T]struct{} {
	s := make(map[T]struct{}, len(ids))
	for _, id := range ids {
		s[id] = struct{}{}
	}

	return s
}

type SubjectCharacter struct {
	CharacterID model.CharacterID `json:"character_id"`
	SubjectID   model.SubjectID   `json:"subject_id"`
	Type        uint8             `json:"type"`
	Order       uint16            `json:"order"`
}

func exportSubjectCharacterRelations(
	q *query.Query, w io.Writer,
	changedSubjectIDs []model.SubjectID,
	changedCharacterIDs []model.CharacterID,
) {
	if len(changedSubjectIDs) > 0 || len(changedCharacterIDs) > 0 {
		// Incremental: match changed subjects OR changed characters.
		for _, sBatch := range batchIDs(changedSubjectIDs) {
			rows, err := q.WithContext(ctx).CharacterSubjects.
				Order(q.CharacterSubjects.SubjectID, q.CharacterSubjects.CrtOrder).
				Where(q.CharacterSubjects.SubjectID.In(sBatch...)).
				Or(q.CharacterSubjects.CharacterID.In(changedCharacterIDs...)).
				Find()
			if err != nil {
				panic(err)
			}

			for _, rel := range rows {
				encode(w, SubjectCharacter{
					CharacterID: rel.CharacterID,
					SubjectID:   rel.SubjectID,
					Type:        rel.CrtType,
					Order:       rel.CrtOrder,
				})
			}
		}

		changedSubSet := toSet(changedSubjectIDs)

		for _, cBatch := range batchIDs(changedCharacterIDs) {
			rows, err := q.WithContext(ctx).CharacterSubjects.
				Order(q.CharacterSubjects.SubjectID, q.CharacterSubjects.CrtOrder).
				Where(q.CharacterSubjects.CharacterID.In(cBatch...)).Find()
			if err != nil {
				panic(err)
			}

			for _, rel := range rows {
				if _, ok := changedSubSet[rel.SubjectID]; ok {
					continue
				}

				encode(w, SubjectCharacter{
					CharacterID: rel.CharacterID,
					SubjectID:   rel.SubjectID,
					Type:        rel.CrtType,
					Order:       rel.CrtOrder,
				})
			}
		}

		return
	}

	// Full mode.
	for i := model.SubjectID(0); i < maxSubjectID; i += defaultStep {
		relations, err := q.WithContext(context.Background()).CharacterSubjects.
			Order(q.CharacterSubjects.SubjectID, q.CharacterSubjects.CrtOrder).
			Where(q.CharacterSubjects.SubjectID.Gt(i), q.CharacterSubjects.SubjectID.Lte(i+defaultStep)).Find()
		if err != nil {
			panic(err)
		}

		for _, rel := range relations {
			encode(w, SubjectCharacter{
				CharacterID: rel.CharacterID,
				SubjectID:   rel.SubjectID,
				Type:        rel.CrtType,
				Order:       rel.CrtOrder,
			})
		}
	}
}

type PersonCharacter struct {
	PersonID    model.PersonID    `json:"person_id"`
	SubjectID   model.SubjectID   `json:"subject_id"`
	CharacterID model.CharacterID `json:"character_id"`
	Type        uint8             `json:"type"`
	Summary     string            `json:"summary"`
}

func exportPersonCharacterRelations(q *query.Query, w io.Writer, changedPersonIDs []model.PersonID) {
	if len(changedPersonIDs) > 0 {
		// Incremental: query only casts for changed persons.
		queryWithChangedIDs(changedPersonIDs,
			func(batch []model.PersonID) ([]*dao.Cast, error) {
				return q.WithContext(ctx).Cast.
					Order(q.Cast.PersonID, q.Cast.CharacterID).
					Where(q.Cast.PersonID.In(batch...)).Find()
			},
			func(rel *dao.Cast) {
				encode(w, PersonCharacter{
					PersonID:    rel.PersonID,
					SubjectID:   rel.SubjectID,
					CharacterID: rel.CharacterID,
					Type:        rel.RltType,
					Summary:     rel.Summary,
				})
			},
		)

		return
	}

	// Full mode.
	for i := model.PersonID(0); i < maxPersonID; i += defaultStep {
		relations, err := q.WithContext(context.Background()).Cast.
			Order(q.Cast.PersonID, q.Cast.CharacterID).
			Where(q.Cast.PersonID.Gt(i), q.Cast.PersonID.Lte(i+defaultStep)).Find()
		if err != nil {
			panic(err)
		}

		for _, rel := range relations {
			encode(w, PersonCharacter{
				PersonID:    rel.PersonID,
				SubjectID:   rel.SubjectID,
				CharacterID: rel.CharacterID,
				Type:        rel.RltType,
				Summary:     rel.Summary,
			})
		}
	}
}

type PersonRelation struct {
	PersonType      string         `json:"person_type"`
	PersonID        model.PersonID `json:"person_id"`
	RelatedPersonID model.PersonID `json:"related_person_id"`
	RelationType    uint32         `json:"relation_type"`
	Spoiler         bool           `json:"spoiler"`
	Ended           bool           `json:"ended"`
}

func exportPersonRelations(q *query.Query, w io.Writer, changedPersonIDs []model.PersonID) {
	if len(changedPersonIDs) > 0 {
		// Incremental: query only relations for changed persons.
		queryWithChangedIDs(changedPersonIDs,
			func(batch []model.PersonID) ([]*dao.PersonRelation, error) {
				return q.WithContext(ctx).PersonRelation.
					Order(q.PersonRelation.PersonID, q.PersonRelation.PersonID).
					Where(q.PersonRelation.PersonID.In(batch...)).Find()
			},
			func(rel *dao.PersonRelation) {
				encode(w, PersonRelation{
					PersonType:      rel.PersonType,
					PersonID:        rel.PersonID,
					RelatedPersonID: rel.RelatedPersonID,
					RelationType:    rel.RelationType,
					Spoiler:         rel.Spoiler,
					Ended:           rel.Ended,
				})
			},
		)

		return
	}

	// Full mode.
	for i := model.PersonID(0); i < maxPersonID; i += defaultStep {
		relations, err := q.WithContext(context.Background()).PersonRelation.
			Order(q.PersonRelation.PersonID, q.PersonRelation.PersonID).
			Where(q.PersonRelation.PersonID.Gt(i), q.PersonRelation.PersonID.Lte(i+defaultStep)).Find()
		if err != nil {
			panic(err)
		}

		for _, rel := range relations {
			encode(w, PersonRelation{
				PersonType:      rel.PersonType,
				PersonID:        rel.PersonID,
				RelatedPersonID: rel.RelatedPersonID,
				RelationType:    rel.RelationType,
				Spoiler:         rel.Spoiler,
				Ended:           rel.Ended,
			})
		}
	}
}

func encode(w io.Writer, object any) {
	if err := json.NewEncoder(w).Encode(object); err != nil {
		panic(err)
	}
}
