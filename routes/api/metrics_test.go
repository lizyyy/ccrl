package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/middlewares"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	routeutils "github.com/muety/wakapi/routes/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// metricsRepoMock implements the metricsRepository interface for testing.
type metricsRepoMock struct {
	mock.Mock
}

func (m *metricsRepoMock) GetDatabaseSize() (int64, error) {
	args := m.Called()
	return args.Get(0).(int64), args.Error(1)
}

// newTestSummary builds a minimal Summary with the given project/language totals.
func newTestSummary(projectTotals map[string]time.Duration) *models.Summary {
	s := &models.Summary{
		Projects:         models.SummaryItems{},
		Languages:        models.SummaryItems{},
		Editors:          models.SummaryItems{},
		OperatingSystems: models.SummaryItems{},
		Machines:         models.SummaryItems{},
		Labels:           models.SummaryItems{},
		Categories:       models.SummaryItems{},
	}
	for key, total := range projectTotals {
		s.Projects = append(s.Projects, &models.SummaryItem{
			Key:   key,
			Total: total,
			Type:  models.SummaryProject,
		})
	}
	return s
}

func newTestCollector(
	userSrvc *mocks.UserServiceMock,
	summarySrvc *mocks.SummaryServiceMock,
	heartbeatSrvc *mocks.HeartbeatServiceMock,
	leaderboardSrvc *mocks.LeaderboardServiceMock,
	keyValueSrvc *mocks.KeyValueServiceMock,
	metricsRepo *metricsRepoMock,
) *MetricsCollector {
	return &MetricsCollector{
		config:          config.Get(),
		userSrvc:        userSrvc,
		summarySrvc:     summarySrvc,
		heartbeatSrvc:   heartbeatSrvc,
		leaderboardSrvc: leaderboardSrvc,
		keyValueSrvc:    keyValueSrvc,
		metricsRepo:     metricsRepo,
	}
}

// ---------- MetricsCollector unit tests ----------

func TestMetricsCollector_GetUserMetrics(t *testing.T) {
	config.Set(config.Empty())

	user := &models.User{ID: "testuser", Location: "UTC"}

	userServiceMock := new(mocks.UserServiceMock)
	summaryServiceMock := new(mocks.SummaryServiceMock)
	heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
	leaderboardServiceMock := new(mocks.LeaderboardServiceMock)
	keyValueServiceMock := new(mocks.KeyValueServiceMock)
	metricsRepo := new(metricsRepoMock)

	collector := newTestCollector(
		userServiceMock,
		summaryServiceMock,
		heartbeatServiceMock,
		leaderboardServiceMock,
		keyValueServiceMock,
		metricsRepo,
	)

	summaryAllTime := newTestSummary(map[string]time.Duration{
		"all-project": 3600 * time.Second,
	})
	summaryToday := newTestSummary(map[string]time.Duration{
		"proj-a": 1800 * time.Second,
		"proj-b": 900 * time.Second,
	})
	summaryToday.Languages = models.SummaryItems{
		{Key: "Go", Total: 1200 * time.Second, Type: models.SummaryLanguage},
	}
	summaryToday.Editors = models.SummaryItems{
		{Key: "VS Code", Total: 2700 * time.Second, Type: models.SummaryEditor},
	}
	summaryToday.OperatingSystems = models.SummaryItems{
		{Key: "Linux", Total: 2700 * time.Second, Type: models.SummaryOS},
	}
	summaryToday.Machines = models.SummaryItems{
		{Key: "laptop", Total: 2700 * time.Second, Type: models.SummaryMachine},
	}
	summaryToday.Labels = models.SummaryItems{
		{Key: "work", Total: 1800 * time.Second, Type: models.SummaryLabel},
	}
	summaryToday.Categories = models.SummaryItems{
		{Key: "coding", Total: 2700 * time.Second, Type: models.SummaryCategory},
	}

	// Aliased is called twice: once for all-time, once for today
	summaryServiceMock.On("Aliased",
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
	).Return(summaryAllTime, nil).Once()
	summaryServiceMock.On("Aliased",
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
	).Return(summaryToday, nil).Once()

	heartbeatServiceMock.On("CountByUser", user).Return(int64(42), nil)
	metricsRepo.On("GetDatabaseSize").Return(int64(1024), nil)

	t.Run("should return all expected user metrics", func(t *testing.T) {
		metrics, err := collector.GetUserMetrics(user)

		assert.NoError(t, err)
		assert.NotNil(t, metrics)

		output := (*metrics).Print()

		// Core user metrics
		assert.Contains(t, output, "wakatime_cumulative_seconds_total")
		assert.Contains(t, output, "wakatime_seconds_total")
		assert.Contains(t, output, "wakatime_heartbeats_total")
		assert.Contains(t, output, "wakatime_heartbeats_total 42")

		// Per-entity metrics
		assert.Contains(t, output, `wakatime_project_seconds_total{name="proj-a"}`)
		assert.Contains(t, output, `wakatime_project_seconds_total{name="proj-b"}`)
		assert.Contains(t, output, `wakatime_language_seconds_total{name="Go"}`)
		assert.Contains(t, output, `wakatime_editor_seconds_total{name="VS Code"}`)
		assert.Contains(t, output, `wakatime_operating_system_seconds_total{name="Linux"}`)
		assert.Contains(t, output, `wakatime_machine_seconds_total{name="laptop"}`)
		assert.Contains(t, output, `wakatime_label_seconds_total{name="work"}`)
		assert.Contains(t, output, `wakatime_category_seconds_total{name="coding"}`)

		// Rank metric (no leaderboard configured, should be 0)
		assert.Contains(t, output, "wakatime_rank")

		// Runtime metrics
		assert.Contains(t, output, "wakatime_goroutines_total")
		assert.Contains(t, output, "wakatime_mem_alloc")
		assert.Contains(t, output, "wakatime_mem_sys")
		assert.Contains(t, output, "wakatime_mem_heap_sys")
		assert.Contains(t, output, "wakatime_mem_heap_idle")
		assert.Contains(t, output, "wakatime_mem_heap_released")
		assert.Contains(t, output, "wakatime_mem_heap_inuse")
		assert.Contains(t, output, "wakatime_mem_stack_sys")
		assert.Contains(t, output, "wakatime_mem_stack_inuse")
		assert.Contains(t, output, "wakatime_paused_total")
		assert.Contains(t, output, "wakatime_num_gc_total")

		// Database metric
		assert.Contains(t, output, "wakatime_db_total_bytes")
		assert.Contains(t, output, "wakatime_db_total_bytes 1024")

		// No admin metrics should be present
		assert.NotContains(t, output, "wakatime_admin_")

		// Check types
		assert.Contains(t, output, "# TYPE wakatime_heartbeats_total gauge")
		assert.Contains(t, output, "# TYPE wakatime_paused_total counter")
		assert.Contains(t, output, "# TYPE wakatime_num_gc_total counter")
	})

	t.Run("should include rank when leaderboard has user", func(t *testing.T) {
		cfg := config.Empty()
		cfg.App.LeaderboardEnabled = true
		config.Set(cfg)

		// Rebuild collector with new config
		collector = newTestCollector(
			userServiceMock,
			summaryServiceMock,
			heartbeatServiceMock,
			leaderboardServiceMock,
			keyValueServiceMock,
			metricsRepo,
		)

		summaryServiceMock.On("Aliased",
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		).Return(summaryAllTime, nil).Once()
		summaryServiceMock.On("Aliased",
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		).Return(summaryToday, nil).Once()

		heartbeatServiceMock.On("CountByUser", user).Return(int64(42), nil)
		metricsRepo.On("GetDatabaseSize").Return(int64(1024), nil)

		scope := models.IntervalKey{"any"}
		leaderboardServiceMock.On("GetDefaultScope").Return(&scope)
		leaderboardServiceMock.On("GetByIntervalAndUser", &scope, user.ID, false).Return(models.Leaderboard{
			{LeaderboardItem: models.LeaderboardItem{UserID: user.ID}, Rank: 5},
		}, nil)

		metrics, err := collector.GetUserMetrics(user)
		assert.NoError(t, err)

		output := (*metrics).Print()
		assert.Contains(t, output, "wakatime_rank 5")
	})

	t.Run("should return error when summary fails", func(t *testing.T) {
		summaryServiceMockErr := new(mocks.SummaryServiceMock)
		summaryServiceMockErr.On("Aliased",
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		).Return((*models.Summary)(nil), assert.AnError)

		collectorErr := newTestCollector(
			userServiceMock,
			summaryServiceMockErr,
			heartbeatServiceMock,
			leaderboardServiceMock,
			keyValueServiceMock,
			metricsRepo,
		)

		// Rebuild collector with original config
		cfg := config.Empty()
		config.Set(cfg)
		collectorErr.config = config.Get()

		metrics, err := collectorErr.GetUserMetrics(user)
		assert.Error(t, err)
		assert.Nil(t, metrics)
	})
}

func TestMetricsCollector_GetAdminMetrics(t *testing.T) {
	config.Set(config.Empty())

	adminUser := &models.User{ID: "admin", IsAdmin: true, Location: "UTC"}
	regularUser := &models.User{ID: "regular", IsAdmin: false, Location: "UTC"}

	userServiceMock := new(mocks.UserServiceMock)
	summaryServiceMock := new(mocks.SummaryServiceMock)
	heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
	leaderboardServiceMock := new(mocks.LeaderboardServiceMock)
	keyValueServiceMock := new(mocks.KeyValueServiceMock)
	metricsRepo := new(metricsRepoMock)

	collector := newTestCollector(
		userServiceMock,
		summaryServiceMock,
		heartbeatServiceMock,
		leaderboardServiceMock,
		keyValueServiceMock,
		metricsRepo,
	)

	activeUsers := []*models.User{
		{ID: "user1", Location: "UTC"},
		{ID: "user2", Location: "UTC"},
	}

	t.Run("should return all expected admin metrics for admin user", func(t *testing.T) {
		keyValueServiceMock.On("GetString", config.KeyLatestTotalTime).Return(&models.KeyStringValue{
			Key:   config.KeyLatestTotalTime,
			Value: "3600s",
		}, nil)

		userServiceMock.On("Count").Return(int(10), nil)
		heartbeatServiceMock.On("Count", true).Return(int64(999), nil)
		userServiceMock.On("GetActive", false).Return(activeUsers, nil)
		heartbeatServiceMock.On("CountByUsers", activeUsers).Return([]*models.CountByUser{
			{User: "user1", Count: 500},
			{User: "user2", Count: 499},
		}, nil)

		userSummary := newTestSummary(map[string]time.Duration{
			"proj": 7200 * time.Second,
		})
		summaryServiceMock.On("Aliased",
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		).Return(userSummary, nil)

		metrics, err := collector.GetAdminMetrics(adminUser)

		assert.NoError(t, err)
		assert.NotNil(t, metrics)

		output := (*metrics).Print()

		assert.Contains(t, output, "wakatime_admin_seconds_total")
		assert.Contains(t, output, "wakatime_admin_seconds_total 3600")
		assert.Contains(t, output, "wakatime_admin_heartbeats_total")
		assert.Contains(t, output, "wakatime_admin_heartbeats_total 999")
		assert.Contains(t, output, "wakatime_admin_users_total")
		assert.Contains(t, output, "wakatime_admin_users_total 10")
		assert.Contains(t, output, "wakatime_admin_users_active_total")
		assert.Contains(t, output, "wakatime_admin_users_active_total 2")

		// Per-user heartbeats
		assert.Contains(t, output, `wakatime_admin_user_heartbeats_total{user="user1"} 500`)
		assert.Contains(t, output, `wakatime_admin_user_heartbeats_total{user="user2"} 499`)

		// Per-user time (from concurrent pool)
		assert.Contains(t, output, `wakatime_admin_user_time_seconds_total{user="user1"} 7200`)
		assert.Contains(t, output, `wakatime_admin_user_time_seconds_total{user="user2"} 7200`)

		// Verify type headers
		assert.Contains(t, output, "# TYPE wakatime_admin_seconds_total gauge")
		assert.Contains(t, output, "# TYPE wakatime_admin_user_heartbeats_total gauge")
	})

	t.Run("should return error for non-admin user", func(t *testing.T) {
		metrics, err := collector.GetAdminMetrics(regularUser)

		assert.Error(t, err)
		assert.Equal(t, "unauthorized", err.Error())
		assert.Nil(t, metrics)
	})
}

// ---------- MetricsHandler HTTP tests ----------

func newTestHandler(
	userServiceMock *mocks.UserServiceMock,
	summaryServiceMock *mocks.SummaryServiceMock,
	heartbeatServiceMock *mocks.HeartbeatServiceMock,
	leaderboardServiceMock *mocks.LeaderboardServiceMock,
	keyValueServiceMock *mocks.KeyValueServiceMock,
	metricsRepo *metricsRepoMock,
) *MetricsHandler {
	collector := newTestCollector(
		userServiceMock,
		summaryServiceMock,
		heartbeatServiceMock,
		leaderboardServiceMock,
		keyValueServiceMock,
		metricsRepo,
	)
	return &MetricsHandler{
		config:    config.Get(),
		userSrvc:  userServiceMock,
		collector: collector,
	}
}

func TestMetricsHandler_Get_Unauthorized(t *testing.T) {
	config.Set(config.Empty())

	router := chi.NewRouter()
	apiRouter := chi.NewRouter()
	apiRouter.Use(middlewares.NewSharedDataMiddleware())
	router.Mount("/api", apiRouter)

	handler := newTestHandler(
		new(mocks.UserServiceMock),
		new(mocks.SummaryServiceMock),
		new(mocks.HeartbeatServiceMock),
		new(mocks.LeaderboardServiceMock),
		new(mocks.KeyValueServiceMock),
		new(metricsRepoMock),
	)

	apiRouter.Get("/metrics", handler.Get)

	t.Run("should return 401 when no user is authenticated", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

func TestMetricsHandler_Get_User(t *testing.T) {
	config.Set(config.Empty())

	router := chi.NewRouter()
	apiRouter := chi.NewRouter()
	apiRouter.Use(middlewares.NewSharedDataMiddleware())
	router.Mount("/api", apiRouter)

	userServiceMock := new(mocks.UserServiceMock)
	summaryServiceMock := new(mocks.SummaryServiceMock)
	heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
	leaderboardServiceMock := new(mocks.LeaderboardServiceMock)
	keyValueServiceMock := new(mocks.KeyValueServiceMock)
	metricsRepo := new(metricsRepoMock)

	handler := newTestHandler(
		userServiceMock,
		summaryServiceMock,
		heartbeatServiceMock,
		leaderboardServiceMock,
		keyValueServiceMock,
		metricsRepo,
	)
	apiRouter.Get("/metrics", handler.Get)

	user := &models.User{ID: "testuser", IsAdmin: false, Location: "UTC"}

	summaryAllTime := newTestSummary(map[string]time.Duration{"proj": 3600 * time.Second})
	summaryToday := newTestSummary(map[string]time.Duration{"proj": 1800 * time.Second})

	summaryServiceMock.On("Aliased",
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
	).Return(summaryAllTime, nil).Once()
	summaryServiceMock.On("Aliased",
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
	).Return(summaryToday, nil).Once()
	heartbeatServiceMock.On("CountByUser", user).Return(int64(100), nil)
	metricsRepo.On("GetDatabaseSize").Return(int64(2048), nil)

	t.Run("should return 200 with user metrics for regular user", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)

		sharedData := config.NewSharedData()
		ctx := context.WithValue(req.Context(), config.KeySharedData, sharedData)
		req = req.WithContext(ctx)
		routeutils.SetPrincipal(req, user)

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "text/plain; charset=utf-8", rec.Header().Get("Content-Type"))

		body := rec.Body.String()

		// User metrics present
		assert.Contains(t, body, "wakatime_heartbeats_total 100")
		assert.Contains(t, body, "wakatime_db_total_bytes 2048")

		// Admin metrics absent
		assert.NotContains(t, body, "wakatime_admin_")
	})
}

func TestMetricsHandler_Get_Admin(t *testing.T) {
	config.Set(config.Empty())

	router := chi.NewRouter()
	apiRouter := chi.NewRouter()
	apiRouter.Use(middlewares.NewSharedDataMiddleware())
	router.Mount("/api", apiRouter)

	userServiceMock := new(mocks.UserServiceMock)
	summaryServiceMock := new(mocks.SummaryServiceMock)
	heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
	leaderboardServiceMock := new(mocks.LeaderboardServiceMock)
	keyValueServiceMock := new(mocks.KeyValueServiceMock)
	metricsRepo := new(metricsRepoMock)

	handler := newTestHandler(
		userServiceMock,
		summaryServiceMock,
		heartbeatServiceMock,
		leaderboardServiceMock,
		keyValueServiceMock,
		metricsRepo,
	)
	apiRouter.Get("/metrics", handler.Get)

	adminUser := &models.User{ID: "admin", IsAdmin: true, Location: "UTC"}
	activeUsers := []*models.User{{ID: "user1", Location: "UTC"}}

	// User metrics mocks
	summaryAllTime := newTestSummary(map[string]time.Duration{"proj": 7200 * time.Second})
	summaryToday := newTestSummary(map[string]time.Duration{"proj": 3600 * time.Second})

	summaryServiceMock.On("Aliased",
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
	).Return(summaryAllTime, nil).Once()
	summaryServiceMock.On("Aliased",
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
	).Return(summaryToday, nil).Once()
	heartbeatServiceMock.On("CountByUser", adminUser).Return(int64(200), nil)
	metricsRepo.On("GetDatabaseSize").Return(int64(4096), nil)

	// Admin metrics mocks
	keyValueServiceMock.On("GetString", config.KeyLatestTotalTime).Return(&models.KeyStringValue{
		Key:   config.KeyLatestTotalTime,
		Value: "7200s",
	}, nil)
	userServiceMock.On("Count").Return(int(5), nil)
	heartbeatServiceMock.On("Count", true).Return(int64(500), nil)
	userServiceMock.On("GetActive", false).Return(activeUsers, nil)
	heartbeatServiceMock.On("CountByUsers", activeUsers).Return([]*models.CountByUser{
		{User: "user1", Count: 300},
	}, nil)

	userSummary := newTestSummary(map[string]time.Duration{"proj": 1000 * time.Second})
	summaryServiceMock.On("Aliased",
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
	).Return(userSummary, nil)

	t.Run("should return 200 with both user and admin metrics for admin user", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)

		sharedData := config.NewSharedData()
		ctx := context.WithValue(req.Context(), config.KeySharedData, sharedData)
		req = req.WithContext(ctx)
		routeutils.SetPrincipal(req, adminUser)

		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "text/plain; charset=utf-8", rec.Header().Get("Content-Type"))

		body := rec.Body.String()

		// User metrics present
		assert.Contains(t, body, "wakatime_heartbeats_total 200")
		assert.Contains(t, body, "wakatime_db_total_bytes 4096")

		// Admin metrics present
		assert.Contains(t, body, "wakatime_admin_seconds_total 7200")
		assert.Contains(t, body, "wakatime_admin_heartbeats_total 500")
		assert.Contains(t, body, "wakatime_admin_users_total 5")
		assert.Contains(t, body, "wakatime_admin_users_active_total 1")
		assert.Contains(t, body, `wakatime_admin_user_heartbeats_total{user="user1"} 300`)

		// Verify output is sorted (metrics are alphabetically sorted by key)
		lines := strings.Split(body, "\n")
		var metricLines []string
		for _, line := range lines {
			if line != "" && !strings.HasPrefix(line, "#") {
				metricLines = append(metricLines, strings.Fields(line)[0])
			}
		}
		for i := 1; i < len(metricLines); i++ {
			// Extract base metric name (without labels) for ordering check
			prev := strings.SplitN(metricLines[i-1], "{", 2)[0]
			curr := strings.SplitN(metricLines[i], "{", 2)[0]
			assert.True(t, prev <= curr,
				"metrics should be sorted: %s should come before or equal to %s", prev, curr)
		}
	})
}
