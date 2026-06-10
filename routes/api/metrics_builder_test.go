package api

import (
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	mm "github.com/muety/wakapi/models/metrics"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newTestUser() *models.User {
	return &models.User{
		ID:       "user1",
		HasData:  true,
		Location: "UTC",
	}
}

func newTestAdminUser() *models.User {
	return &models.User{
		ID:       "admin1",
		HasData:  true,
		IsAdmin:  true,
		Location: "UTC",
	}
}

func newTestSummary(projects []string, languages []string) *models.Summary {
	s := &models.Summary{
		UserID: "user1",
	}
	for _, p := range projects {
		*s.GetByType(models.SummaryProject) = append(*s.GetByType(models.SummaryProject), &models.SummaryItem{
			Key:   p,
			Total: 3600,
			Type:  models.SummaryProject,
		})
	}
	for _, l := range languages {
		*s.GetByType(models.SummaryLanguage) = append(*s.GetByType(models.SummaryLanguage), &models.SummaryItem{
			Key:   l,
			Total: 1800,
			Type:  models.SummaryLanguage,
		})
	}
	return s
}

func fakeRuntimeStats() (runtime.MemStats, int) {
	return runtime.MemStats{
		Alloc:        1024,
		Sys:          2048,
		HeapSys:      4096,
		HeapIdle:     512,
		HeapReleased: 256,
		HeapInuse:    3584,
		StackSys:     128,
		StackInuse:   64,
		PauseTotalNs: 999,
		NumGC:        5,
	}, 10
}

func fakeQueueMetrics() []*config.JobQueueMetrics {
	return []*config.JobQueueMetrics{
		{Queue: "wakapi.default", EnqueuedJobs: 3, FinishedJobs: 42},
	}
}

func fakeDatabaseSize() (int64, error) {
	return 1048576, nil
}

func newTestBuilder(
	summarySrvc *mocks.SummaryServiceMock,
	heartbeatSrvc *mocks.HeartbeatServiceMock,
	leaderboardSrvc *mocks.LeaderboardServiceMock,
	keyValueSrvc *mocks.KeyValueServiceMock,
	userSrvc *mocks.UserServiceMock,
) *MetricsBuilder {
	b := NewMetricsBuilder(userSrvc, summarySrvc, heartbeatSrvc, leaderboardSrvc, keyValueSrvc, fakeDatabaseSize)
	b.GetRuntimeStats = fakeRuntimeStats
	b.GetQueueMetrics = fakeQueueMetrics
	return b
}

func findMetric(metrics *mm.Metrics, name string) []mm.Metric {
	var found []mm.Metric
	for _, m := range *metrics {
		if m.Key() == name {
			found = append(found, m)
		}
	}
	return found
}

func printedOutput(metrics *mm.Metrics) string {
	sorted := mm.Metrics(append(mm.Metrics{}, *metrics...))
	sort.Sort(sorted)
	return sorted.Print()
}

func TestBuildUserMetrics(t *testing.T) {
	cfg := config.Empty()
	cfg.App.LeaderboardEnabled = true
	config.Set(cfg)

	user := newTestUser()
	summaryAllTime := newTestSummary([]string{"project1"}, []string{"Go"})
	summaryToday := newTestSummary([]string{"project1", "project2"}, []string{"Go", "Python"})

	summarySrvc := new(mocks.SummaryServiceMock)
	heartbeatSrvc := new(mocks.HeartbeatServiceMock)
	leaderboardSrvc := new(mocks.LeaderboardServiceMock)
	keyValueSrvc := new(mocks.KeyValueServiceMock)
	userSrvc := new(mocks.UserServiceMock)

	// Mock: two Aliased calls (all-time + today)
	summarySrvc.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(summaryAllTime, nil).Once()
	summarySrvc.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(summaryToday, nil).Once()

	heartbeatSrvc.On("CountByUser", user).Return(int64(500), nil)

	leaderboardSrvc.On("GetDefaultScope").Return(models.IntervalPast7Days)
	leaderboardSrvc.On("GetByIntervalAndUser", models.IntervalPast7Days, "user1", false).
		Return(models.Leaderboard{
			{LeaderboardItem: models.LeaderboardItem{UserID: "user1"}, Rank: 3},
		}, nil)

	builder := newTestBuilder(summarySrvc, heartbeatSrvc, leaderboardSrvc, keyValueSrvc, userSrvc)
	metrics, err := builder.BuildUserMetrics(user)

	require.NoError(t, err)
	require.NotNil(t, metrics)

	output := printedOutput(metrics)

	t.Run("should contain cumulative seconds metric", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_cumulative_seconds_total")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_cumulative_seconds_total 3600", m[0].Print())
	})

	t.Run("should contain today's seconds metric", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_seconds_total")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_seconds_total 7200", m[0].Print())
	})

	t.Run("should contain heartbeats metric", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_heartbeats_total")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_heartbeats_total 500", m[0].Print())
	})

	t.Run("should contain per-project metrics", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_project_seconds_total")
		assert.Len(t, m, 2)
		assert.Contains(t, output, `wakatime_project_seconds_total{name="project1"} 3600`)
		assert.Contains(t, output, `wakatime_project_seconds_total{name="project2"} 3600`)
	})

	t.Run("should contain per-language metrics", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_language_seconds_total")
		assert.Len(t, m, 2)
		assert.Contains(t, output, `wakatime_language_seconds_total{name="Go"} 1800`)
		assert.Contains(t, output, `wakatime_language_seconds_total{name="Python"} 1800`)
	})

	t.Run("should contain rank metric", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_rank")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_rank 3", m[0].Print())
	})

	t.Run("should contain runtime metrics with injected values", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_goroutines_total")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_goroutines_total 10", m[0].Print())

		m = findMetric(metrics, "wakatime_mem_alloc")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_mem_alloc 1024", m[0].Print())

		m = findMetric(metrics, "wakatime_mem_sys")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_mem_sys 2048", m[0].Print())

		m = findMetric(metrics, "wakatime_mem_heap_inuse")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_mem_heap_inuse 3584", m[0].Print())
	})

	t.Run("should contain GC counter metrics", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_paused_total")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_paused_total 999", m[0].Print())

		m = findMetric(metrics, "wakatime_num_gc_total")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_num_gc_total 5", m[0].Print())
	})

	t.Run("should contain database size metric", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_db_total_bytes")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_db_total_bytes 1048576", m[0].Print())
	})

	t.Run("should contain queue metrics with labels", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_queue_jobs_enqueued")
		require.Len(t, m, 1)
		assert.Equal(t, `wakatime_queue_jobs_enqueued{queue="wakapi.default"} 3`, m[0].Print())

		m = findMetric(metrics, "wakatime_queue_jobs_total_finished")
		require.Len(t, m, 1)
		assert.Equal(t, `wakatime_queue_jobs_total_finished{queue="wakapi.default"} 42`, m[0].Print())
	})

	t.Run("should not contain admin metrics", func(t *testing.T) {
		assert.NotContains(t, output, "wakatime_admin_")
	})

	t.Run("should produce valid prometheus format", func(t *testing.T) {
		assert.Contains(t, output, "# HELP wakatime_heartbeats_total")
		assert.Contains(t, output, "# TYPE wakatime_heartbeats_total gauge")
		assert.Contains(t, output, "# TYPE wakatime_paused_total counter")
		assert.Contains(t, output, "# TYPE wakatime_num_gc_total counter")
		assert.Contains(t, output, "# TYPE wakatime_queue_jobs_total_finished counter")
	})

	t.Run("output should be sorted alphabetically by metric name", func(t *testing.T) {
		lines := strings.Split(strings.TrimSpace(output), "\n")
		var metricNames []string
		for _, line := range lines {
			if strings.HasPrefix(line, "#") || line == "" {
				continue
			}
			name := strings.Split(line, "{")[0]
			name = strings.Split(name, " ")[0]
			metricNames = append(metricNames, name)
		}
		for i := 1; i < len(metricNames); i++ {
			assert.True(t, metricNames[i-1] <= metricNames[i],
				"metrics not sorted: %s should come before %s", metricNames[i-1], metricNames[i])
		}
	})

	summarySrvc.AssertExpectations(t)
	heartbeatSrvc.AssertExpectations(t)
	leaderboardSrvc.AssertExpectations(t)
}

func TestBuildUserMetrics_LeaderboardDisabled(t *testing.T) {
	cfg := config.Empty()
	cfg.App.LeaderboardEnabled = false
	config.Set(cfg)

	user := newTestUser()
	summary := newTestSummary([]string{"project1"}, nil)

	summarySrvc := new(mocks.SummaryServiceMock)
	heartbeatSrvc := new(mocks.HeartbeatServiceMock)
	leaderboardSrvc := new(mocks.LeaderboardServiceMock)
	keyValueSrvc := new(mocks.KeyValueServiceMock)
	userSrvc := new(mocks.UserServiceMock)

	summarySrvc.On("Aliased", mock.Anything, mock.Anything, user, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(summary, nil)
	heartbeatSrvc.On("CountByUser", user).Return(int64(10), nil)

	builder := newTestBuilder(summarySrvc, heartbeatSrvc, leaderboardSrvc, keyValueSrvc, userSrvc)
	metrics, err := builder.BuildUserMetrics(user)

	require.NoError(t, err)

	m := findMetric(metrics, "wakatime_rank")
	require.Len(t, m, 1)
	assert.Equal(t, "wakatime_rank 0", m[0].Print())

	leaderboardSrvc.AssertNotCalled(t, "GetDefaultScope")
	leaderboardSrvc.AssertNotCalled(t, "GetByIntervalAndUser", mock.Anything, mock.Anything, mock.Anything)
}

func TestBuildAdminMetrics(t *testing.T) {
	cfg := config.Empty()
	config.Set(cfg)

	admin := newTestAdminUser()
	activeUser1 := &models.User{ID: "active1", HasData: true, Location: "UTC"}
	activeUser2 := &models.User{ID: "active2", HasData: true, Location: "UTC"}
	activeUsers := []*models.User{activeUser1, activeUser2}

	summarySrvc := new(mocks.SummaryServiceMock)
	heartbeatSrvc := new(mocks.HeartbeatServiceMock)
	leaderboardSrvc := new(mocks.LeaderboardServiceMock)
	keyValueSrvc := new(mocks.KeyValueServiceMock)
	userSrvc := new(mocks.UserServiceMock)

	keyValueSrvc.On("GetString", config.KeyLatestTotalTime).
		Return(&models.KeyStringValue{Key: config.KeyLatestTotalTime, Value: "86400s"}, nil)
	userSrvc.On("Count").Return(10, nil)
	heartbeatSrvc.On("Count", true).Return(5000, nil)
	userSrvc.On("GetActive", false).Return(activeUsers, nil)
	heartbeatSrvc.On("CountByUsers", activeUsers).Return([]*models.CountByUser{
		{User: "active1", Count: 300},
		{User: "active2", Count: 200},
	}, nil)

	userSummary := &models.Summary{
		Projects: models.SummaryItems{
			{Key: "p1", Total: 7200, Type: models.SummaryProject},
		},
	}
	summarySrvc.On("Aliased", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(userSummary, nil)

	builder := newTestBuilder(summarySrvc, heartbeatSrvc, leaderboardSrvc, keyValueSrvc, userSrvc)
	metrics, err := builder.BuildAdminMetrics(admin)

	require.NoError(t, err)
	require.NotNil(t, metrics)

	output := printedOutput(metrics)

	t.Run("should contain admin total seconds", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_admin_seconds_total")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_admin_seconds_total 86400", m[0].Print())
	})

	t.Run("should contain admin heartbeats total", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_admin_heartbeats_total")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_admin_heartbeats_total 5000", m[0].Print())
	})

	t.Run("should contain admin users total", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_admin_users_total")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_admin_users_total 10", m[0].Print())
	})

	t.Run("should contain admin active users", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_admin_users_active_total")
		require.Len(t, m, 1)
		assert.Equal(t, "wakatime_admin_users_active_total 2", m[0].Print())
	})

	t.Run("should contain per-user heartbeats", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_admin_user_heartbeats_total")
		assert.Len(t, m, 2)
		assert.Contains(t, output, `wakatime_admin_user_heartbeats_total{user="active1"} 300`)
		assert.Contains(t, output, `wakatime_admin_user_heartbeats_total{user="active2"} 200`)
	})

	t.Run("should contain per-user time metrics", func(t *testing.T) {
		m := findMetric(metrics, "wakatime_admin_user_time_seconds_total")
		assert.Len(t, m, 2)
		assert.Contains(t, output, `wakatime_admin_user_time_seconds_total{user="active1"} 7200`)
		assert.Contains(t, output, `wakatime_admin_user_time_seconds_total{user="active2"} 7200`)
	})

	t.Run("should produce valid prometheus format for admin metrics", func(t *testing.T) {
		assert.Contains(t, output, "# HELP wakatime_admin_seconds_total")
		assert.Contains(t, output, "# TYPE wakatime_admin_seconds_total gauge")
		assert.Contains(t, output, "# HELP wakatime_admin_user_heartbeats_total")
		assert.Contains(t, output, "# TYPE wakatime_admin_user_heartbeats_total gauge")
	})

	summarySrvc.AssertExpectations(t)
	heartbeatSrvc.AssertExpectations(t)
	userSrvc.AssertExpectations(t)
	keyValueSrvc.AssertExpectations(t)
}

func TestBuildAdminMetrics_NonAdmin(t *testing.T) {
	cfg := config.Empty()
	config.Set(cfg)

	user := newTestUser()

	summarySrvc := new(mocks.SummaryServiceMock)
	heartbeatSrvc := new(mocks.HeartbeatServiceMock)
	leaderboardSrvc := new(mocks.LeaderboardServiceMock)
	keyValueSrvc := new(mocks.KeyValueServiceMock)
	userSrvc := new(mocks.UserServiceMock)

	builder := newTestBuilder(summarySrvc, heartbeatSrvc, leaderboardSrvc, keyValueSrvc, userSrvc)
	metrics, err := builder.BuildAdminMetrics(user)

	assert.Error(t, err)
	assert.Nil(t, metrics)
	assert.Contains(t, err.Error(), "unauthorized")
}
