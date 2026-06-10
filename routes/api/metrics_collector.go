package api

import (
	"errors"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"github.com/alitto/pond/v2"
	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/helpers"
	"github.com/muety/wakapi/models"
	v1 "github.com/muety/wakapi/models/compat/wakatime/v1"
	mm "github.com/muety/wakapi/models/metrics"
	"github.com/muety/wakapi/services"
	"github.com/muety/wakapi/utils"
)

// metricsRepository abstracts the repository dependency for testability.
type metricsRepository interface {
	GetDatabaseSize() (int64, error)
}

// MetricsCollector builds Wakapi Prometheus metrics independently of HTTP concerns.
// It can be used and tested without an HTTP handler.
type MetricsCollector struct {
	config          *conf.Config
	userSrvc        services.IUserService
	summarySrvc     services.ISummaryService
	heartbeatSrvc   services.IHeartbeatService
	leaderboardSrvc services.ILeaderboardService
	keyValueSrvc    services.IKeyValueService
	metricsRepo     metricsRepository
}

// NewMetricsCollector creates a new collector wired to the given service dependencies.
func NewMetricsCollector(
	userService services.IUserService,
	summaryService services.ISummaryService,
	heartbeatService services.IHeartbeatService,
	leaderboardService services.ILeaderboardService,
	keyValueService services.IKeyValueService,
	metricsRepo metricsRepository,
) *MetricsCollector {
	return &MetricsCollector{
		config:          conf.Get(),
		userSrvc:        userService,
		summarySrvc:     summaryService,
		heartbeatSrvc:   heartbeatService,
		leaderboardSrvc: leaderboardService,
		keyValueSrvc:    keyValueService,
		metricsRepo:     metricsRepo,
	}
}

// GetUserMetrics builds all Prometheus metrics for a single authenticated (non-admin) user.
func (c *MetricsCollector) GetUserMetrics(user *models.User) (*mm.Metrics, error) {
	var metrics mm.Metrics

	summaryAllTime, err := c.summarySrvc.Aliased(time.Time{}, time.Now(), user, c.summarySrvc.Retrieve, nil, nil, false)
	if err != nil {
		conf.Log().Error("failed to retrieve all time summary for metric", "userID", user.ID, "error", err)
		return nil, err
	}

	from, to := helpers.MustResolveIntervalRawTZ("today", user.TZ(), user.StartOfWeekDay())

	summaryToday, err := c.summarySrvc.Aliased(from, to, user, c.summarySrvc.Retrieve, nil, nil, false)
	if err != nil {
		conf.Log().Error("failed to retrieve today's summary for metric", "userID", user.ID, "error", err)
		return nil, err
	}

	heartbeatCount, err := c.heartbeatSrvc.CountByUser(user)
	if err != nil {
		conf.Log().Error("failed to count heartbeats for metric", "userID", user.ID, "error", err)
		return nil, err
	}

	var leaderboard models.Leaderboard
	if c.config.App.LeaderboardEnabled {
		leaderboard, err = c.leaderboardSrvc.GetByIntervalAndUser(c.leaderboardSrvc.GetDefaultScope(), user.ID, false)
		if err != nil {
			conf.Log().Error("failed to fetch leaderboard for metric", "userID", user.ID, "error", err)
			return nil, err
		}
	}

	// User Metrics

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_cumulative_seconds_total",
		Desc:   DescAllTime,
		Value:  int64(v1.NewAllTimeFrom(summaryAllTime).Data.TotalSeconds),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_seconds_total",
		Desc:   DescTotal,
		Value:  int64(summaryToday.TotalTime().Seconds()),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_heartbeats_total",
		Desc:   DescHeartbeats,
		Value:  int64(heartbeatCount),
		Labels: []mm.Label{},
	})

	for _, p := range summaryToday.Projects {
		metrics = append(metrics, &mm.GaugeMetric{
			Name:   MetricsPrefix + "_project_seconds_total",
			Desc:   DescProjects,
			Value:  int64(summaryToday.TotalTimeByKey(models.SummaryProject, p.Key).Seconds()),
			Labels: []mm.Label{{Key: "name", Value: p.Key}},
		})
	}

	for _, l := range summaryToday.Languages {
		metrics = append(metrics, &mm.GaugeMetric{
			Name:   MetricsPrefix + "_language_seconds_total",
			Desc:   DescLanguages,
			Value:  int64(summaryToday.TotalTimeByKey(models.SummaryLanguage, l.Key).Seconds()),
			Labels: []mm.Label{{Key: "name", Value: l.Key}},
		})
	}

	for _, e := range summaryToday.Editors {
		metrics = append(metrics, &mm.GaugeMetric{
			Name:   MetricsPrefix + "_editor_seconds_total",
			Desc:   DescEditors,
			Value:  int64(summaryToday.TotalTimeByKey(models.SummaryEditor, e.Key).Seconds()),
			Labels: []mm.Label{{Key: "name", Value: e.Key}},
		})
	}

	for _, o := range summaryToday.OperatingSystems {
		metrics = append(metrics, &mm.GaugeMetric{
			Name:   MetricsPrefix + "_operating_system_seconds_total",
			Desc:   DescOperatingSystems,
			Value:  int64(summaryToday.TotalTimeByKey(models.SummaryOS, o.Key).Seconds()),
			Labels: []mm.Label{{Key: "name", Value: o.Key}},
		})
	}

	for _, m := range summaryToday.Machines {
		metrics = append(metrics, &mm.GaugeMetric{
			Name:   MetricsPrefix + "_machine_seconds_total",
			Desc:   DescMachines,
			Value:  int64(summaryToday.TotalTimeByKey(models.SummaryMachine, m.Key).Seconds()),
			Labels: []mm.Label{{Key: "name", Value: m.Key}},
		})
	}

	for _, m := range summaryToday.Labels {
		metrics = append(metrics, &mm.GaugeMetric{
			Name:   MetricsPrefix + "_label_seconds_total",
			Desc:   DescLabels,
			Value:  int64(summaryToday.TotalTimeByKey(models.SummaryLabel, m.Key).Seconds()),
			Labels: []mm.Label{{Key: "name", Value: m.Key}},
		})
	}

	for _, m := range summaryToday.Categories {
		metrics = append(metrics, &mm.GaugeMetric{
			Name:   MetricsPrefix + "_category_seconds_total",
			Desc:   DescCategories,
			Value:  int64(summaryToday.TotalTimeByKey(models.SummaryCategory, m.Key).Seconds()),
			Labels: []mm.Label{{Key: "name", Value: m.Key}},
		})
	}

	var userRank int64
	if leaderboard.HasUser(user.ID) {
		userRank = int64(leaderboard[0].Rank)
	}
	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_rank",
		Desc:   DescRank,
		Value:  userRank,
		Labels: nil,
	})

	// Runtime metrics
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_goroutines_total",
		Desc:   DescGoroutines,
		Value:  int64(runtime.NumGoroutine()),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_mem_alloc",
		Desc:   DescMemAlloc,
		Value:  int64(memStats.Alloc), // same as HeapAlloc
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_mem_sys",
		Desc:   DescMemSys,
		Value:  int64(memStats.Sys),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_mem_heap_sys",
		Desc:   DescMemHeapSys,
		Value:  int64(memStats.HeapSys),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_mem_heap_idle",
		Desc:   DescMemHeapIdle,
		Value:  int64(memStats.HeapIdle),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_mem_heap_released",
		Desc:   DescMemHeapReleased,
		Value:  int64(memStats.HeapReleased),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_mem_heap_inuse",
		Desc:   DescMemHeapInuse,
		Value:  int64(memStats.HeapInuse),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_mem_stack_sys",
		Desc:   DescMemStackSys,
		Value:  int64(memStats.StackSys),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_mem_stack_inuse",
		Desc:   DescMemStackInuse,
		Value:  int64(memStats.StackInuse),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.CounterMetric{
		Name:   MetricsPrefix + "_paused_total",
		Desc:   DescPausedTotal,
		Value:  int64(memStats.PauseTotalNs),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.CounterMetric{
		Name:   MetricsPrefix + "_num_gc_total",
		Desc:   DescNumGCTotal,
		Value:  int64(memStats.NumGC),
		Labels: []mm.Label{},
	})

	// Database metrics
	dbSize, err := c.metricsRepo.GetDatabaseSize()
	if err != nil {
		slog.Warn("failed to get database size", "error", err)
	}

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_db_total_bytes",
		Desc:   DescDatabaseSize,
		Value:  dbSize,
		Labels: []mm.Label{},
	})

	// Miscellaneous
	for _, qm := range conf.GetQueueMetrics() {
		metrics = append(metrics, &mm.GaugeMetric{
			Name:   MetricsPrefix + "_queue_jobs_enqueued",
			Value:  int64(qm.EnqueuedJobs),
			Desc:   DescJobQueueEnqueued,
			Labels: []mm.Label{{Key: "queue", Value: qm.Queue}},
		})

		metrics = append(metrics, &mm.CounterMetric{
			Name:   MetricsPrefix + "_queue_jobs_total_finished",
			Value:  int64(qm.FinishedJobs),
			Desc:   DescJobQueueTotalFinished,
			Labels: []mm.Label{{Key: "queue", Value: qm.Queue}},
		})
	}

	return &metrics, nil
}

// GetAdminMetrics builds Prometheus metrics visible only to admin users.
func (c *MetricsCollector) GetAdminMetrics(user *models.User) (*mm.Metrics, error) {
	var metrics mm.Metrics

	t0 := time.Now()
	slog.Debug("start admin metrics calculation")

	if !user.IsAdmin {
		return nil, errors.New("unauthorized")
	}

	var totalSeconds int
	if t, err := c.keyValueSrvc.GetString(conf.KeyLatestTotalTime); err == nil && t != nil && t.Value != "" {
		if d, err := time.ParseDuration(t.Value); err == nil {
			totalSeconds = int(d.Seconds())
		}
	}

	totalUsers, _ := c.userSrvc.Count()
	totalHeartbeats, _ := c.heartbeatSrvc.Count(true)
	slog.Debug("finished counting users and heartbeats", "duration", time.Since(t0))

	activeUsers, err := c.userSrvc.GetActive(false)
	if err != nil {
		conf.Log().Error("failed to retrieve active users for metric", "error", err)
		return nil, err
	}
	slog.Debug("finished getting active users", "duration", time.Since(t0))

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_admin_seconds_total",
		Desc:   DescAdminTotalTime,
		Value:  int64(totalSeconds),
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_admin_heartbeats_total",
		Desc:   DescAdminTotalHeartbeats,
		Value:  totalHeartbeats,
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_admin_users_total",
		Desc:   DescAdminTotalUsers,
		Value:  totalUsers,
		Labels: []mm.Label{},
	})

	metrics = append(metrics, &mm.GaugeMetric{
		Name:   MetricsPrefix + "_admin_users_active_total",
		Desc:   DescAdminActiveUsers,
		Value:  int64(len(activeUsers)),
		Labels: []mm.Label{},
	})

	// Count per-user heartbeats

	userCounts, err := c.heartbeatSrvc.CountByUsers(activeUsers)
	if err != nil {
		conf.Log().Error("failed to count heartbeats for active users", "error", err.Error())
		return nil, err
	}

	for _, uc := range userCounts {
		metrics = append(metrics, &mm.GaugeMetric{
			Name:   MetricsPrefix + "_admin_user_heartbeats_total",
			Desc:   DescAdminUserHeartbeats,
			Value:  uc.Count,
			Labels: []mm.Label{{Key: "user", Value: uc.User}},
		})
	}
	slog.Debug("finished counting heartbeats by user", "duration", time.Since(t0))

	// Get per-user total activity

	_, from, to := helpers.ResolveIntervalTZ(models.IntervalAny, time.Local, time.Monday)
	to = to.Truncate(time.Hour)

	wp := pond.NewPool(utils.HalfCPUs())
	lock := sync.RWMutex{}

	for i := range activeUsers {
		wp.Submit(func() {
			summary, err := c.summarySrvc.Aliased(from, to, activeUsers[i], c.summarySrvc.Retrieve, nil, nil, false) // only using aliased because aliased has caching
			if err != nil {
				conf.Log().Error("failed to get total time for user as part of metrics", "userID", activeUsers[i].ID, "error", err)
				return
			}
			lock.Lock()
			defer lock.Unlock()
			metrics = append(metrics, &mm.GaugeMetric{
				Name:   MetricsPrefix + "_admin_user_time_seconds_total",
				Desc:   DescAdminUserTime,
				Value:  int64(summary.TotalTime().Seconds()),
				Labels: []mm.Label{{Key: "user", Value: activeUsers[i].ID}},
			})
		})
	}

	wp.StopAndWait()
	slog.Debug("finished retrieving total activity time by user", "duration", time.Since(t0))

	return &metrics, nil
}
