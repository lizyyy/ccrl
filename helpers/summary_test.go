package helpers

import (
	"net/http"
	"testing"

	"github.com/muety/wakapi/models"
	"github.com/stretchr/testify/assert"
)

func TestParseSummaryFilters_WritesOnly_True(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/?writes_only=true", nil)
	filters := ParseSummaryFilters(r)

	assert.True(t, filters.Category.Exists())
	assert.True(t, filters.Category.MatchAny("coding"))
	assert.False(t, filters.Category.MatchAny("browsing"))
}

func TestParseSummaryFilters_WritesOnly_False(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/?writes_only=false", nil)
	filters := ParseSummaryFilters(r)

	assert.False(t, filters.Category.Exists())
}

func TestParseSummaryFilters_WritesOnly_Absent(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	filters := ParseSummaryFilters(r)

	assert.False(t, filters.Category.Exists())
}

func TestParseSummaryFilters_WritesOnly_DoesNotOverrideCategory(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/?category=browsing&writes_only=true", nil)
	filters := ParseSummaryFilters(r)

	assert.True(t, filters.Category.Exists())
	assert.True(t, filters.Category.MatchAny("browsing"))
	assert.False(t, filters.Category.MatchAny("coding"))
}

func TestParseSummaryFilters_WritesOnly_WithOtherFilters(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/?writes_only=true&project=myproject&language=Go", nil)
	filters := ParseSummaryFilters(r)

	assert.True(t, filters.Category.Exists())
	assert.True(t, filters.Category.MatchAny("coding"))
	assert.True(t, filters.Project.Exists())
	assert.True(t, filters.Project.MatchAny("myproject"))
	assert.True(t, filters.Language.Exists())
	assert.True(t, filters.Language.MatchAny("Go"))
}

func TestParseSummaryFilters_BasicFilters(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/?project=wakapi&editor=vscode&operating_system=Linux&machine=dev1&label=oss&branch=main", nil)
	filters := ParseSummaryFilters(r)

	assert.True(t, filters.Project.MatchAny("wakapi"))
	assert.True(t, filters.Editor.MatchAny("vscode"))
	assert.True(t, filters.OS.MatchAny("Linux"))
	assert.True(t, filters.Machine.MatchAny("dev1"))
	assert.True(t, filters.Label.MatchAny("oss"))
	assert.True(t, filters.Branch.MatchAny("main"))
	assert.False(t, filters.Category.Exists())
}

func TestParseSummaryFilters_CategoryExplicit(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/?category=coding", nil)
	filters := ParseSummaryFilters(r)

	assert.True(t, filters.Category.Exists())
	assert.True(t, filters.Category.MatchAny("coding"))
	assert.Equal(t, 1, len(filters.Category))
}

func TestParseSummaryFilters_WritesOnly_ResultFiltering(t *testing.T) {
	// Simulate a summary with both coding and browsing categories
	summary := &models.Summary{
		Categories: models.SummaryItems{
			{Type: models.SummaryCategory, Key: "coding", Total: 3600},
			{Type: models.SummaryCategory, Key: "browsing", Total: 600},
		},
		Projects: models.SummaryItems{
			{Type: models.SummaryProject, Key: "myproject", Total: 4200},
		},
		Languages: models.SummaryItems{
			{Type: models.SummaryLanguage, Key: "Go", Total: 4200},
		},
	}

	// Parse writes_only=true filter
	r, _ := http.NewRequest(http.MethodGet, "/?writes_only=true", nil)
	filters := ParseSummaryFilters(r)

	// Verify the filter matches coding durations but not browsing
	codingDuration := &models.Duration{Category: "coding"}
	browsingDuration := &models.Duration{Category: "browsing"}

	assert.True(t, filters.MatchDuration(codingDuration))
	assert.False(t, filters.MatchDuration(browsingDuration))

	// Verify applying the filter on summary items keeps only coding
	filterElem := filters.OneOrEmpty()
	filtered := summary.ApplyFilter(filterElem)
	assert.Equal(t, 1, len(filtered.Categories))
	assert.Equal(t, "coding", filtered.Categories[0].Key)
}
