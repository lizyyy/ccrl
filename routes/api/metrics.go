package api

import (
	"log/slog"
	"net/http"
	"sort"

	"github.com/go-chi/chi/v5"
	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/middlewares"
	mm "github.com/muety/wakapi/models/metrics"
	"github.com/muety/wakapi/repositories"
	"github.com/muety/wakapi/services"
)

const (
	MetricsPrefix = "wakatime"

	DescHeartbeats       = "Total number of tracked heartbeats."
	DescAllTime          = "Total seconds (all time)."
	DescTotal            = "Total seconds."
	DescEditors          = "Total seconds for each editor."
	DescProjects         = "Total seconds for each project."
	DescLanguages        = "Total seconds for each language."
	DescOperatingSystems = "Total seconds for each operating system."
	DescMachines         = "Total seconds for each machine."
	DescLabels           = "Total seconds for each project label."
	DescCategories       = "Total seconds for each category."
	DescRank             = "User's current rank in the public leaderboard."

	DescAdminTotalTime       = "Total seconds (all users, all time)."
	DescAdminTotalHeartbeats = "Total number of tracked heartbeats (all users, all time)"
	DescAdminUserHeartbeats  = "Total number of tracked heartbeats by user (all time)."
	DescAdminUserTime        = "Total tracked activity in seconds (all time) (active users only)."
	DescAdminTotalUsers      = "Total number of registered users."
	DescAdminActiveUsers     = "Number of active users."

	DescJobQueueEnqueued      = "Number of jobs currently enqueued"
	DescJobQueueTotalFinished = "Total number of processed jobs"

	DescMemAlloc        = "Total number of bytes currently allocated for heap"
	DescMemSys          = "Total number of bytes currently obtained from the OS"
	DescMemHeapSys      = "Total number of bytes currently obtained from the OS for heap"
	DescMemHeapIdle     = "Total number of bytes currently allocated for heap but unused"
	DescMemHeapReleased = "Total number of idling heap memory in bytes released back to the OD"
	DescMemHeapInuse    = "Total number of bytes currently allocated and used for heap"
	DescMemStackSys     = "Total number of bytes currently obtained from the OS for stack"
	DescMemStackInuse   = "Total number of bytes currently allocated and used for stack"
	DescPausedTotal     = "Total cumulative nanoseconds stop-the-world pause time due to GC"
	DescNumGCTotal      = "Total cumulative number of GC cycles"
	DescGoroutines      = "Total number of currently running goroutines"
	DescDatabaseSize    = "Total database size in bytes"
)

type MetricsHandler struct {
	config    *conf.Config
	userSrvc  services.IUserService
	collector *MetricsCollector
}

func NewMetricsHandler(userService services.IUserService, summaryService services.ISummaryService, heartbeatService services.IHeartbeatService, leaderboardService services.ILeaderboardService, keyValueService services.IKeyValueService, metricsRepo *repositories.MetricsRepository) *MetricsHandler {
	return &MetricsHandler{
		config:   conf.Get(),
		userSrvc: userService,
		collector: NewMetricsCollector(
			userService,
			summaryService,
			heartbeatService,
			leaderboardService,
			keyValueService,
			metricsRepo,
		),
	}
}

func (h *MetricsHandler) RegisterRoutes(router chi.Router) {
	if !h.config.Security.ExposeMetrics {
		return
	}

	slog.Info("exposing prometheus metrics under /api/metrics")

	r := chi.NewRouter()
	r.Use(middlewares.NewAuthenticateMiddleware(h.userSrvc).Handler)
	r.Get("/", h.Get)

	router.Mount("/metrics", r)
}

func (h *MetricsHandler) Get(w http.ResponseWriter, r *http.Request) {
	reqUser := middlewares.GetPrincipal(r)
	if reqUser == nil {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(conf.ErrUnauthorized))
		return
	}

	var metrics mm.Metrics

	if userMetrics, err := h.collector.GetUserMetrics(reqUser); err != nil {
		conf.Log().Request(r).Error("error occurred", "error", err.Error())
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(conf.ErrInternalServerError))
		return
	} else {
		for _, m := range *userMetrics {
			metrics = append(metrics, m)
		}
	}

	if reqUser.IsAdmin {
		if adminMetrics, err := h.collector.GetAdminMetrics(reqUser); err != nil {
			conf.Log().Request(r).Error("error occurred", "error", err.Error())
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(conf.ErrInternalServerError))
			return
		} else {
			for _, m := range *adminMetrics {
				metrics = append(metrics, m)
			}
		}
	}

	sort.Sort(metrics)

	w.Header().Set("content-type", "text/plain; charset=utf-8")
	w.Write([]byte(metrics.Print()))
}
