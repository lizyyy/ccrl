package helpers

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseSummaryFilters_EntityParam(t *testing.T) {
	r := httptest.NewRequest("GET", "/?entity=/home/bob/dev/wakapi.go", nil)
	filters := ParseSummaryFilters(r)

	assert.True(t, filters.Entity.Exists())
	assert.Equal(t, "/home/bob/dev/wakapi.go", filters.Entity[0])
	assert.False(t, filters.Branch.Exists())
}

func TestParseSummaryFilters_BranchParam(t *testing.T) {
	r := httptest.NewRequest("GET", "/?branch=master", nil)
	filters := ParseSummaryFilters(r)

	assert.True(t, filters.Branch.Exists())
	assert.Equal(t, "master", filters.Branch[0])
	assert.False(t, filters.Entity.Exists())
}

func TestParseSummaryFilters_BothEntityAndBranch(t *testing.T) {
	r := httptest.NewRequest("GET", "/?entity=/home/bob/dev/wakapi.go&branch=master", nil)
	filters := ParseSummaryFilters(r)

	assert.True(t, filters.Entity.Exists())
	assert.Equal(t, "/home/bob/dev/wakapi.go", filters.Entity[0])
	assert.True(t, filters.Branch.Exists())
	assert.Equal(t, "master", filters.Branch[0])
}

func TestParseSummaryFilters_AllParams(t *testing.T) {
	r := httptest.NewRequest("GET",
		"/?project=wakapi&language=Go&editor=GoLand&machine=desktop"+
			"&operating_system=Linux&branch=master&entity=/home/bob/dev/main.go"+
			"&category=coding&label=oss", nil)
	filters := ParseSummaryFilters(r)

	assert.True(t, filters.Project.Exists())
	assert.True(t, filters.Language.Exists())
	assert.True(t, filters.Editor.Exists())
	assert.True(t, filters.Machine.Exists())
	assert.True(t, filters.OS.Exists())
	assert.True(t, filters.Branch.Exists())
	assert.True(t, filters.Entity.Exists())
	assert.True(t, filters.Category.Exists())
	assert.True(t, filters.Label.Exists())
}
