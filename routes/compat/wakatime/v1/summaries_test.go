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

func TestParseTimeoutParam(t *testing.T) {
	tests := []struct {
		name      string
		query     string
		wantNil   bool
		wantVal   time.Duration
		wantError bool
	}{
		{"no timeout param", "", true, 0, false},
		{"valid timeout 60s", "timeout=60", false, 60 * time.Second, false},
		{"valid timeout 120s", "timeout=120", false, 120 * time.Second, false},
		{"valid timeout 3600s", "timeout=3600", false, 3600 * time.Second, false},
		{"invalid non-integer", "timeout=abc", true, 0, true},
		{"invalid float", "timeout=1.5", true, 0, true},
		{"invalid too small", "timeout=10", true, 0, true},
		{"invalid too large", "timeout=9999", true, 0, true},
		{"invalid zero", "timeout=0", true, 0, true},
		{"invalid negative", "timeout=-1", true, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/test?"+tt.query, nil)
			got, err := parseTimeoutParam(req)

			if tt.wantError && err == nil {
				t.Errorf("expected error, got nil")
			}
			if !tt.wantError && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if tt.wantNil && got != nil {
				t.Errorf("expected nil, got %v", *got)
			}
			if !tt.wantNil {
				if got == nil {
					t.Errorf("expected %v, got nil", tt.wantVal)
				} else if *got != tt.wantVal {
					t.Errorf("expected %v, got %v", tt.wantVal, *got)
				}
			}
		})
	}
}

func TestSummariesHandler_Get_WithTimeout(t *testing.T) {
	config.Set(config.Empty())

	testUser := &models.User{
		ID:     "TestUser",
		ApiKey: "test-user-api-key",
	}

	emptySummary := &models.Summary{
		UserID:   testUser.ID,
		FromTime: models.CustomTime(time.Now().Add(-1 * time.Hour)),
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

		handler := NewSummariesHandler(userServiceMock, summaryServiceMock)
		handler.RegisterRoutes(apiRouter)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/compat/wakatime/v1/users/{user}/summaries?range=today&timeout=abc", nil)
		req = withUrlParam(req, "user", testUser.ID)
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

		handler := NewSummariesHandler(userServiceMock, summaryServiceMock)
		handler.RegisterRoutes(apiRouter)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/compat/wakatime/v1/users/{user}/summaries?range=today&timeout=10", nil)
		req = withUrlParam(req, "user", testUser.ID)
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

		handler := NewSummariesHandler(userServiceMock, summaryServiceMock)
		handler.RegisterRoutes(apiRouter)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/compat/wakatime/v1/users/{user}/summaries?range=today", nil)
		req = withUrlParam(req, "user", testUser.ID)
		req.Header.Add("Authorization", authHeader)

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
		}
		summaryServiceMock.AssertCalled(t, "Aliased",
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
			mock.MatchedBy(func(d *time.Duration) bool { return d == nil }),
			mock.Anything,
		)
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
				return d != nil && *d == 120*time.Second
			}),
			mock.Anything,
		).Return(emptySummary, nil)

		handler := NewSummariesHandler(userServiceMock, summaryServiceMock)
		handler.RegisterRoutes(apiRouter)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/compat/wakatime/v1/users/{user}/summaries?range=today&timeout=120", nil)
		req = withUrlParam(req, "user", testUser.ID)
		req.Header.Add("Authorization", authHeader)

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
		}
		summaryServiceMock.AssertCalled(t, "Aliased",
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
			mock.MatchedBy(func(d *time.Duration) bool {
				return d != nil && *d == 120*time.Second
			}),
			mock.Anything,
		)
	})
}
