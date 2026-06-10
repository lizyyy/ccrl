package helpers

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/muety/wakapi/models"
	"github.com/stretchr/testify/assert"
)

func TestParseSummaryFilters_Entity(t *testing.T) {
	// Regression test: ?entity= query param must map to SummaryEntity, not SummaryBranch
	q := url.Values{}
	q.Set("entity", "/home/bob/dev/main.go")
	q.Set("project", "wakapi")

	r := &http.Request{URL: &url.URL{RawQuery: q.Encode()}}
	filters := ParseSummaryFilters(r)

	// Entity filter must be set
	assert.NotNil(t, filters.Entity)
	assert.True(t, filters.Entity.Exists())
	assert.Equal(t, "/home/bob/dev/main.go", filters.Entity[0])

	// Branch filter must NOT be set (was the bug)
	assert.False(t, filters.Branch.Exists())

	// Project filter should also be set
	assert.True(t, filters.Project.Exists())
	assert.Equal(t, "wakapi", filters.Project[0])
}

func TestParseSummaryFilters_AllTypes(t *testing.T) {
	q := url.Values{}
	q.Set("project", "wakapi")
	q.Set("language", "Go")
	q.Set("editor", "GoLand")
	q.Set("machine", "desktop")
	q.Set("operating_system", "Linux")
	q.Set("label", "oss")
	q.Set("branch", "master")
	q.Set("entity", "/home/bob/main.go")
	q.Set("category", "coding")

	r := &http.Request{URL: &url.URL{RawQuery: q.Encode()}}
	filters := ParseSummaryFilters(r)

	assert.True(t, filters.Project.Exists())
	assert.True(t, filters.Language.Exists())
	assert.True(t, filters.Editor.Exists())
	assert.True(t, filters.Machine.Exists())
	assert.True(t, filters.OS.Exists())
	assert.True(t, filters.Label.Exists())
	assert.True(t, filters.Branch.Exists())
	assert.True(t, filters.Entity.Exists())
	assert.True(t, filters.Category.Exists())

	// Verify each maps to the right value
	assert.Equal(t, "wakapi", filters.Project[0])
	assert.Equal(t, "Go", filters.Language[0])
	assert.Equal(t, "GoLand", filters.Editor[0])
	assert.Equal(t, "desktop", filters.Machine[0])
	assert.Equal(t, "Linux", filters.OS[0])
	assert.Equal(t, "oss", filters.Label[0])
	assert.Equal(t, "master", filters.Branch[0])
	assert.Equal(t, "/home/bob/main.go", filters.Entity[0])
	assert.Equal(t, "coding", filters.Category[0])
}

func TestParseSummaryFilters_Empty(t *testing.T) {
	r := &http.Request{URL: &url.URL{RawQuery: ""}}
	filters := ParseSummaryFilters(r)

	assert.True(t, filters.IsEmpty())
}

func TestParseSummaryFilters_EntityDoesNotSetBranch(t *testing.T) {
	// Explicit regression test: setting only ?entity= must not populate Branch
	q := url.Values{}
	q.Set("entity", "main.go")

	r := &http.Request{URL: &url.URL{RawQuery: q.Encode()}}
	filters := ParseSummaryFilters(r)

	_, entityType, _ := filters.One()
	assert.Equal(t, models.SummaryEntity, entityType)
}
