package entdbadapter

import (
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	dialectSql "entgo.io/ent/dialect/sql"
	entSchema "entgo.io/ent/dialect/sql/schema"
	"entgo.io/ent/schema/field"
	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/fastschema/fastschema/db"
	"github.com/fastschema/fastschema/pkg/utils"
	"github.com/fastschema/fastschema/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var groupSchemaJSON = `{
	"name": "group",
	"namespace": "groups",
	"label_field": "name",
	"fields": [
		{
      "name": "name",
      "label": "Name",
      "type": "string",
      "unique": true
    },
		{
			"name": "cars",
			"label": "Cars",
			"type": "relation",
			"relation": {
				"type": "o2m",
				"schema": "car",
				"field": "group",
				"owner": true
			}
		},
		{
			"name": "parent",
			"label": "Parent",
			"type": "relation",
			"relation": {
				"type": "o2m",
				"schema": "group",
				"field": "children"
			}
		},
		{
			"name": "children",
			"label": "Children",
			"type": "relation",
			"relation": {
				"type": "o2m",
				"schema": "group",
				"field": "parent",
				"owner": true
			}
		}
	]
}`

var carSchemaJSON = `{
	"name": "car",
	"namespace": "cars",
	"label_field": "name",
	"fields": [
		{
      "name": "name",
      "label": "Name",
      "type": "string",
      "unique": true
    },
		{
      "name": "year",
      "label": "Year",
      "type": "uint"
    },
		{
			"name": "group",
			"label": "Group",
			"type": "relation",
			"relation": {
				"type": "o2m",
				"schema": "group",
				"field": "cars"
			}
		}
	]
}`

func TestCreateFieldPredicate(t *testing.T) {
	type args struct {
		name               string
		predicate          *db.Predicate
		expectSQLPredicate *dialectSql.Predicate
		expectError        error
	}

	tests := []args{
		{
			name:               "EQ",
			predicate:          db.EQ("name", "John"),
			expectSQLPredicate: dialectSql.EQ("name", "John"),
		},
		{
			name:               "NEQ",
			predicate:          db.NEQ("name", "John"),
			expectSQLPredicate: dialectSql.NEQ("name", "John"),
		},
		{
			name:               "GT",
			predicate:          db.GT("age", 5),
			expectSQLPredicate: dialectSql.GT("age", 5),
		},
		{
			name:               "GTE",
			predicate:          db.GTE("age", 5),
			expectSQLPredicate: dialectSql.GTE("age", 5),
		},
		{
			name:               "LT",
			predicate:          db.LT("age", 5),
			expectSQLPredicate: dialectSql.LT("age", 5),
		},
		{
			name:               "LTE",
			predicate:          db.LTE("age", 5),
			expectSQLPredicate: dialectSql.LTE("age", 5),
		},
		{
			name:               "Like",
			predicate:          db.Like("name", "%John%"),
			expectSQLPredicate: dialectSql.Like("name", "%John%"),
		},
		{
			name: "LikeInvalid",
			predicate: &db.Predicate{
				Field:    "name",
				Operator: db.OpLike,
				Value:    1,
			},
			expectError: errors.New("value of field name.$like = 1 (int) must be string"),
		},
		{
			name:               "In",
			predicate:          db.In("name", []any{"John", "Doe"}),
			expectSQLPredicate: dialectSql.In("name", []any{"John", "Doe"}...),
		},
		{
			name: "InInvalid",
			predicate: &db.Predicate{
				Field:    "name",
				Operator: db.OpIN,
				Value:    1,
			},
			expectError: errors.New("value of field name.$in = 1 (int) must be an array"),
		},
		{
			name:               "NotIn",
			predicate:          db.NotIn("name", []any{"John", "Doe"}),
			expectSQLPredicate: dialectSql.NotIn("name", []any{"John", "Doe"}...),
		},
		{
			name:               "Null",
			predicate:          db.Null("name", true),
			expectSQLPredicate: dialectSql.IsNull("name"),
		},
		{
			name:               "NotNull",
			predicate:          db.Null("name", false),
			expectSQLPredicate: dialectSql.NotNull("name"),
		},
		{
			name: "Invalid",
			predicate: &db.Predicate{
				Field:    "name",
				Operator: db.OpInvalid,
			},
			expectError: errors.New("operator invalid not supported"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotFn, err := CreateFieldPredicate(tt.predicate)
			assert.Equal(t, tt.expectError, err)

			if tt.expectError == nil {
				selector := dialectSql.Select("*").From(dialectSql.Table("users"))
				got := gotFn(selector)

				if tt.expectSQLPredicate != nil {
					expectQuery, expectArgs := tt.expectSQLPredicate.Query()
					gotQuery, gotArgs := got.Query()

					assert.Contains(t, gotQuery, expectQuery)
					assert.Equal(t, expectArgs, gotArgs)
				} else {
					assert.Nil(t, got)
				}
			}
		})
	}
}

func TestCreateEntPredicates(t *testing.T) {
	sb := &schema.Builder{}

	groupSchema := &schema.Schema{}
	assert.Nil(t, json.Unmarshal([]byte(groupSchemaJSON), groupSchema))
	assert.NoError(t, groupSchema.Init(false))

	carSchema := &schema.Schema{}
	assert.Nil(t, json.Unmarshal([]byte(carSchemaJSON), carSchema))
	assert.NoError(t, carSchema.Init(false))

	sb.AddSchema(groupSchema)
	sb.AddSchema(carSchema)
	assert.NoError(t, sb.Init())

	client, err := NewMockExpectClient(func(d *sql.DB) db.Client {
		driver := utils.Must(NewEntClient(&db.Config{
			Driver: "sqlmock",
		}, sb, dialectSql.OpenDB(dialect.MySQL, d)))
		return driver
	}, sb, func(m sqlmock.Sqlmock) {
		m.ExpectBegin()
		m.ExpectExec("SELECT 1").WillReturnResult(sqlmock.NewResult(1, 1))
	}, false)
	require.NoError(t, err)
	assert.NotNil(t, client)

	entAdapter, ok := client.(EntAdapter)
	require.True(t, ok)

	carModel := &Model{
		client:  entAdapter,
		columns: []*Column{},
		schema:  carSchema,
		entIDColumn: &entSchema.Column{
			Name:      "id",
			Type:      field.TypeUint64,
			Increment: true,
			Unique:    true,
		},
		entTable: &entSchema.Table{
			Name:        "cars",
			Columns:     []*entSchema.Column{},
			PrimaryKey:  []*entSchema.Column{},
			ForeignKeys: []*entSchema.ForeignKey{},
			Annotation: &entsql.Annotation{
				Charset:   "utf8mb4",
				Collation: "utf8mb4_unicode_ci",
			},
		},
	}

	type args struct {
		name        string
		predicates  []*db.Predicate
		expectQuery string
		expectArgs  []any
	}

	tests := []args{
		{
			name:       "Nil",
			predicates: []*db.Predicate{nil},
		},
		{
			name: "And",
			predicates: []*db.Predicate{
				db.Like("name", "%car%"),
				db.GT("year", 2000),
			},
			expectQuery: "`cars`.`name` LIKE ? AND `cars`.`year` > ?",
			expectArgs:  []any{"%car%", 2000},
		},
		{
			name: "Or",
			predicates: []*db.Predicate{
				db.Or(
					db.Like("name", "%car%"),
					db.GT("year", 2000),
				),
			},
			expectQuery: "`cars`.`name` LIKE ? OR `cars`.`year` > ?",
			expectArgs:  []any{"%car%", 2000},
		},
		{
			name: "Relation",
			predicates: []*db.Predicate{
				db.GT("year", 2000),
				{
					Field:              "name",
					Operator:           db.OpLike,
					Value:              "%group%",
					RelationFieldNames: []string{"group", "parent"},
				},
			},
			expectQuery: "`cars`.`year` > ? AND EXISTS (SELECT `groups`.`id` FROM `groups` WHERE `cars`.`group_id` = `groups`.`id` AND EXISTS (SELECT `groups_edge`.`id` FROM `groups` AS `groups_edge` WHERE `groups`.`parent_id` = `groups_edge`.`id` AND `groups_edge`.`name` LIKE ?))",
			expectArgs:  []any{2000, "%group%"},
		},
		{
			// Regression: 3-level nested relation filter car.group.cars.name.
			// The terminal field `name` must be generated against the deepest
			// target model (car, reached via group.cars), not against the
			// intermediate model (group).
			name: "RelationNested3Levels",
			predicates: []*db.Predicate{
				{
					Field:              "name",
					Operator:           db.OpLike,
					Value:              "%group%",
					RelationFieldNames: []string{"group", "cars"},
				},
			},
			expectQuery: "EXISTS (SELECT `groups`.`id` FROM `groups` WHERE `cars`.`group_id` = `groups`.`id` AND EXISTS (SELECT `cars`.`group_id` FROM `cars` WHERE `groups`.`id` = `cars`.`group_id` AND `cars`.`name` LIKE ?))",
			expectArgs:  []any{"%group%"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selector := dialectSql.Select("*").From(dialectSql.Table("cars"))
			gotFn, err := createEntPredicates(entAdapter, carModel, tt.predicates)
			assert.NoError(t, err)
			got := gotFn(selector)

			gotQuery, gotArgs := dialectSql.And(got...).Query()
			assert.Equal(t, tt.expectQuery, gotQuery)
			assert.Equal(t, tt.expectArgs, gotArgs)
		})
	}
}

// newCarGroupTestModel builds an ent adapter and a car *Model backed by the
// car/group schemas, for exercising relation predicates.
func newCarGroupTestModel(t *testing.T) (EntAdapter, *Model) {
	sb := &schema.Builder{}

	groupSchema := &schema.Schema{}
	require.NoError(t, json.Unmarshal([]byte(groupSchemaJSON), groupSchema))
	require.NoError(t, groupSchema.Init(false))

	carSchema := &schema.Schema{}
	require.NoError(t, json.Unmarshal([]byte(carSchemaJSON), carSchema))
	require.NoError(t, carSchema.Init(false))

	sb.AddSchema(groupSchema)
	sb.AddSchema(carSchema)
	require.NoError(t, sb.Init())

	client, err := NewMockExpectClient(func(d *sql.DB) db.Client {
		driver := utils.Must(NewEntClient(&db.Config{
			Driver: "sqlmock",
		}, sb, dialectSql.OpenDB(dialect.MySQL, d)))
		return driver
	}, sb, func(m sqlmock.Sqlmock) {
		m.ExpectBegin()
		m.ExpectExec("SELECT 1").WillReturnResult(sqlmock.NewResult(1, 1))
	}, false)
	require.NoError(t, err)

	entAdapter, ok := client.(EntAdapter)
	require.True(t, ok)

	carModel := &Model{
		client:  entAdapter,
		columns: []*Column{},
		schema:  carSchema,
		entIDColumn: &entSchema.Column{
			Name:      "id",
			Type:      field.TypeUint64,
			Increment: true,
			Unique:    true,
		},
		entTable: &entSchema.Table{
			Name:        "cars",
			Columns:     []*entSchema.Column{},
			PrimaryKey:  []*entSchema.Column{},
			ForeignKeys: []*entSchema.ForeignKey{},
			Annotation: &entsql.Annotation{
				Charset:   "utf8mb4",
				Collation: "utf8mb4_unicode_ci",
			},
		},
	}

	return entAdapter, carModel
}

// TestCreateRelationsPredicateUsesTargetModel locks the behavior that the
// terminal predicate of a relation chain is resolved against the relation's
// TARGET model, not its source model.
//
// The chain starts at car.group (-> group). The terminal predicate itself
// carries a further relation hop "cars" (group.cars -> car). The source model
// "car" has no "cars" field, while the target model "group" does. Therefore:
//   - resolving the terminal predicate against the source model (the bug)
//     errors with "field car.cars not found";
//   - resolving it against the target model (the fix) succeeds.
//
// This is the scenario the previous base-case bug (passing `model` instead of
// `entTargetModel`) would have broken, while leaving simple-field chains
// unaffected because those build column names from the selector.
func TestCreateRelationsPredicateUsesTargetModel(t *testing.T) {
	entAdapter, carModel := newCarGroupTestModel(t)

	// Represents car.group.cars.name LIKE %group% — the terminal predicate
	// carries its own relation hop ("cars"), so building it requires the
	// target model (group), which owns the "cars" relation.
	lastFieldPredicate := &db.Predicate{
		Field:              "name",
		Operator:           db.OpLike,
		Value:              "%group%",
		RelationFieldNames: []string{"cars"},
	}

	fn, err := createRelationsPredicate(entAdapter, carModel, lastFieldPredicate, "group")
	require.NoError(t, err)

	selector := dialectSql.Select("*").From(dialectSql.Table("cars"))
	got := fn(selector)
	gotQuery, gotArgs := got.Query()

	assert.Contains(t, gotQuery, "LIKE")
	assert.Equal(t, []any{"%group%"}, gotArgs)
}
