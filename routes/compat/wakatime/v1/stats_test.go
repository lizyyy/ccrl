package v1

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/middlewares"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	"github.com/stretchr/testify/mock"
)

func TestStatsHandler_Get_WithTimeout(t *testing.T) {
	config.Set(config.Empty())

	testUser := &models.User{
		ID:               "StatsTestUser",
		ApiKey:           "stats-test-api-key",
		ShareDataMaxDays: 30,
		ShareEditors:     true,
		ShareLanguages:   true,
		ShareProjects:    true,
		ShareOSs:         true,
		ShareMachines:    true,
	}

	emptySummary := &models.Summary{
		UserID:   testUser.ID,
		User:     testUser,
		FromTime: models.CustomTime(time.Now().Add(-7 * 24 * time.Hour)),
		ToTime:   models.CustomTime(time.Now()),
	}

	authHeader := fmt.Sprintf("Bearer %s", base64.StdEncoding.EncodeToString([]byte(testUser.ApiKey)))

	t.Run("should return 400 for non-integer timeout", func(t *testing.T) {
		router := chi.NewRouter()
		apiRouter := chi.NewRouter()
		apiRouter.Use(middlewares.NewSharedDataMiddleware())
		router.Mount("/api", apiRouter)

		userServiceMock := new(mocks.UserServiceMock)
		userServiceMock.On("GetUserById", testUser.ID).Return(testUser, nil)
		userServiceMock.On("GetUserByKey", testUser.ApiKey, false).Return(testUser, nil)

		summaryServiceMock := new(mocks.SummaryServiceMock)

		handler := NewStatsHandler(userServiceMock, summaryServiceMock)
		handler.RegisterRoutes(apiRouter)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/compat/wakatime/v1/users/StatsTestUser/stats/last_7_days?timeout=abc", nil)
		req.Header.Add("Authorization", authHeader)

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
		}
		summaryServiceMock.AssertNotCalled(t, "Aliased")
	})

	t.Run("should return 400 for out-of-range timeout", func(t *testing.T) {
		router := chi.NewRouter()
		apiRouter := chi.NewRouter()
		apiRouter.Use(middlewares.NewSharedDataMiddleware())
		router.Mount("/api", apiRouter)

		userServiceMock := new(mocks.UserServiceMock)
		userServiceMock.On("GetUserById", testUser.ID).Return(testUser, nil)
		userServiceMock.On("GetUserByKey", testUser.ApiKey, false).Return(testUser, nil)

		summaryServiceMock := new(mocks.SummaryServiceMock)

		handler := NewStatsHandler(userServiceMock, summaryServiceMock)
		handler.RegisterRoutes(apiRouter)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/compat/wakatime/v1/users/StatsTestUser/stats/last_7_days?timeout=5", nil)
		req.Header.Add("Authorization", authHeader)

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d: %s", http.StatusBadRequest, rec.Code, rec.Body.String())
		}
		summaryServiceMock.AssertNotCalled(t, "Aliased")
	})

	t.Run("should pass nil timeout when not specified", func(t *testing.T) {
		router := chi.NewRouter()
		apiRouter := chi.NewRouter()
		apiRouter.Use(middlewares.NewSharedDataMiddleware())
		router.Mount("/api", apiRouter)

		userServiceMock := new(mocks.UserServiceMock)
		userServiceMock.On("GetUserById", testUser.ID).Return(testUser, nil)
		userServiceMock.On("GetUserByKey", testUser.ApiKey, false).Return(testUser, nil)

		summaryServiceMock := new(mocks.SummaryServiceMock)
		summaryServiceMock.On("Aliased",
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
			mock.MatchedBy(func(d *time.Duration) bool { return d == nil }),
			mock.Anything,
		).Return(emptySummary, nil)

		handler := NewStatsHandler(userServiceMock, summaryServiceMock)
		handler.RegisterRoutes(apiRouter)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/compat/wakatime/v1/users/StatsTestUser/stats/last_7_days", nil)
		req.Header.Add("Authorization", authHeader)

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
		}
	})

	t.Run("should pass custom timeout when specified", func(t *testing.T) {
		router := chi.NewRouter()
		apiRouter := chi.NewRouter()
		apiRouter.Use(middlewares.NewSharedDataMiddleware())
		router.Mount("/api", apiRouter)

		userServiceMock := new(mocks.UserServiceMock)
		userServiceMock.On("GetUserById", testUser.ID).Return(testUser, nil)
		userServiceMock.On("GetUserByKey", testUser.ApiKey, false).Return(testUser, nil)

		summaryServiceMock := new(mocks.SummaryServiceMock)
		summaryServiceMock.On("Aliased",
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
			mock.MatchedBy(func(d *time.Duration) bool {
				return d != nil && *d == 300*time.Second
			}),
			mock.Anything,
		).Return(emptySummary, nil)

		handler := NewStatsHandler(userServiceMock, summaryServiceMock)
		handler.RegisterRoutes(apiRouter)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/compat/wakatime/v1/users/StatsTestUser/stats/last_7_days?timeout=300", nil)
		req.Header.Add("Authorization", authHeader)

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
		}
	})
}
