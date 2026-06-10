package helpers

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseSummaryFilters_EntityAndBranch(t *testing.T) {
	t.Run("entity param filters by entity not branch", func(t *testing.T) {
		r, _ := http.NewRequest(http.MethodGet, "/?entity=main.go", nil)
		filters := ParseSummaryFilters(r)

		assert.True(t, filters.Entity.Exists())
		assert.True(t, filters.Entity.MatchAny("main.go"))
		assert.False(t, filters.Branch.Exists(), "entity param must not populate branch filter")
	})

	t.Run("branch param filters by branch not entity", func(t *testing.T) {
		r, _ := http.NewRequest(http.MethodGet, "/?branch=develop", nil)
		filters := ParseSummaryFilters(r)

		assert.True(t, filters.Branch.Exists())
		assert.True(t, filters.Branch.MatchAny("develop"))
		assert.False(t, filters.Entity.Exists(), "branch param must not populate entity filter")
	})

	t.Run("entity and branch params set independent filters", func(t *testing.T) {
		r, _ := http.NewRequest(http.MethodGet, "/?entity=utils.go&branch=main", nil)
		filters := ParseSummaryFilters(r)

		assert.True(t, filters.Entity.Exists())
		assert.True(t, filters.Entity.MatchAny("utils.go"))
		assert.False(t, filters.Entity.MatchAny("main"))

		assert.True(t, filters.Branch.Exists())
		assert.True(t, filters.Branch.MatchAny("main"))
		assert.False(t, filters.Branch.MatchAny("utils.go"))
	})
}
