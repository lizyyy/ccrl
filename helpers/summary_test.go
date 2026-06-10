package helpers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/muety/wakapi/models"
	"github.com/stretchr/testify/assert"
)

func TestParseSummaryFilters_EntityAndBranch(t *testing.T) {
	// Regression test: entity filter was incorrectly mapped to SummaryBranch.
	// ?entity= should populate Filters.Entity, ?branch= should populate Filters.Branch.

	tests := []struct {
		name           string
		query          string
		expectBranch   models.OrFilter
		expectEntity   models.OrFilter
		expectProject  models.OrFilter
		expectLanguage models.OrFilter
	}{
		{
			name:         "entity only",
			query:        "?entity=main.go",
			expectEntity: models.OrFilter{"main.go"},
		},
		{
			name:         "branch only",
			query:        "?branch=feature-x",
			expectBranch: models.OrFilter{"feature-x"},
		},
		{
			name:         "entity and branch together",
			query:        "?entity=main.go&branch=feature-x",
			expectEntity: models.OrFilter{"main.go"},
			expectBranch: models.OrFilter{"feature-x"},
		},
		{
			name:         "entity does not leak into branch",
			query:        "?entity=main.go",
			expectBranch: nil,
			expectEntity: models.OrFilter{"main.go"},
		},
		{
			name:          "multiple filters combined",
			query:         "?entity=main.go&branch=main&project=wakapi&language=Go",
			expectEntity:  models.OrFilter{"main.go"},
			expectBranch:  models.OrFilter{"main"},
			expectProject: models.OrFilter{"wakapi"},
			expectLanguage: models.OrFilter{"Go"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/summary"+tc.query, nil)
			filters := ParseSummaryFilters(req)

			assert.Equal(t, tc.expectBranch, filters.Branch, "Branch filter mismatch")
			assert.Equal(t, tc.expectEntity, filters.Entity, "Entity filter mismatch")
			assert.Equal(t, tc.expectProject, filters.Project, "Project filter mismatch")
			assert.Equal(t, tc.expectLanguage, filters.Language, "Language filter mismatch")
		})
	}
}
