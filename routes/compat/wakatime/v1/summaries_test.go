package v1

import (
	"encoding/base64"
	"fmt"
	"io"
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
	"github.com/stretchr/testify/mock"
)

func TestSummariesHandler_Timeout(t *testing.T) {
	config.Set(config.Empty())

	mockSummary := &models.Summary{
		UserID:   adminUser.ID,
		FromTime: models.CustomTime(time.Now().UTC()),
		ToTime:   models.CustomTime(time.Now().UTC().Add(time.Hour)),
	}

	authHeader := fmt.Sprintf("Bearer %s", base64.StdEncoding.EncodeToString([]byte(adminUser.ApiKey)))

	setupTest := func() (*chi.Mux, *mocks.SummaryServiceMock, *time.Duration) {
		userServiceMock := new(mocks.UserServiceMock)
		userServiceMock.On("GetUserByKey", adminUser.ApiKey, false).Return(adminUser, nil)
		userServiceMock.On("GetUserById", adminUser.ID).Return(adminUser, nil)

		summaryServiceMock := new(mocks.SummaryServiceMock)
		var capturedTimeout *time.Duration

		handler := NewSummariesHandler(userServiceMock, summaryServiceMock)

		router := chi.NewRouter()
		apiRouter := chi.NewRouter()
		apiRouter.Use(middlewares.NewSharedDataMiddleware())
		router.Mount("/api", apiRouter)
		handler.RegisterRoutes(apiRouter)

		return router, summaryServiceMock, capturedTimeout
	}

	makeRequest := func(router *chi.Mux, query string) *http.Response {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet,
			"/api/compat/wakatime/v1/users/current/summaries?range=today"+query, nil)
		req = withUrlParam(req, "user", "current")
		req.Header.Set("Authorization", authHeader)
		router.ServeHTTP(rec, req)
		return rec.Result()
	}

	t.Run("no timeout param passes nil to Aliased", func(t *testing.T) {
		router, summaryMock, _ := setupTest()

		var captured *time.Duration
		summaryMock.On("Aliased",
			mock.Anything, mock.Anything, adminUser, mock.Anything, &models.Filters{},
			(*time.Duration)(nil), mock.Anything,
		).Return(mockSummary, nil).Once().
			Run(func(args mock.Arguments) { captured = nil })

		res := makeRequest(router, "")
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(res.Body)
			t.Fatalf("expected 200, got %d: %s", res.StatusCode, string(body))
		}
		summaryMock.AssertExpectations(t)
		if captured != nil {
			t.Errorf("expected nil timeout, got %v", *captured)
		}
	})

	t.Run("valid timeout 300s is forwarded to Aliased", func(t *testing.T) {
		router, summaryMock, _ := setupTest()

		var captured *time.Duration
		timeoutVal := 300 * time.Second
		summaryMock.On("Aliased",
			mock.Anything, mock.Anything, adminUser, mock.Anything, &models.Filters{},
			&timeoutVal, mock.Anything,
		).Return(mockSummary, nil).Once().
			Run(func(args mock.Arguments) {
				if args.Get(5) != nil {
					captured = args.Get(5).(*time.Duration)
				}
			})

		res := makeRequest(router, "&timeout=300")
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(res.Body)
			t.Fatalf("expected 200, got %d: %s", res.StatusCode, string(body))
		}
		summaryMock.AssertExpectations(t)
		if captured == nil || *captured != 300*time.Second {
			if captured == nil {
				t.Errorf("expected 300s timeout, got nil")
			} else {
				t.Errorf("expected 300s timeout, got %v", *captured)
			}
		}
	})

	t.Run("valid timeout at lower boundary 60s", func(t *testing.T) {
		router, summaryMock, _ := setupTest()

		var captured *time.Duration
		timeoutVal := 60 * time.Second
		summaryMock.On("Aliased",
			mock.Anything, mock.Anything, adminUser, mock.Anything, &models.Filters{},
			&timeoutVal, mock.Anything,
		).Return(mockSummary, nil).Once().
			Run(func(args mock.Arguments) {
				if args.Get(5) != nil {
					captured = args.Get(5).(*time.Duration)
				}
			})

		res := makeRequest(router, "&timeout=60")
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(res.Body)
			t.Fatalf("expected 200, got %d: %s", res.StatusCode, string(body))
		}
		summaryMock.AssertExpectations(t)
		if captured == nil || *captured != 60*time.Second {
			t.Errorf("expected 60s timeout, got %v", captured)
		}
	})

	t.Run("valid timeout at upper boundary 3600s", func(t *testing.T) {
		router, summaryMock, _ := setupTest()

		var captured *time.Duration
		timeoutVal := 3600 * time.Second
		summaryMock.On("Aliased",
			mock.Anything, mock.Anything, adminUser, mock.Anything, &models.Filters{},
			&timeoutVal, mock.Anything,
		).Return(mockSummary, nil).Once().
			Run(func(args mock.Arguments) {
				if args.Get(5) != nil {
					captured = args.Get(5).(*time.Duration)
				}
			})

		res := makeRequest(router, "&timeout=3600")
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(res.Body)
			t.Fatalf("expected 200, got %d: %s", res.StatusCode, string(body))
		}
		summaryMock.AssertExpectations(t)
		if captured == nil || *captured != 3600*time.Second {
			t.Errorf("expected 3600s timeout, got %v", captured)
		}
	})

	t.Run("non-numeric timeout returns 400", func(t *testing.T) {
		router, _, _ := setupTest()

		res := makeRequest(router, "&timeout=abc")
		defer res.Body.Close()

		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", res.StatusCode)
		}
		body, _ := io.ReadAll(res.Body)
		if !strings.Contains(string(body), "invalid 'timeout' parameter") {
			t.Errorf("expected timeout error message, got: %s", string(body))
		}
	})

	t.Run("timeout below minimum returns 400", func(t *testing.T) {
		router, _, _ := setupTest()

		res := makeRequest(router, "&timeout=30")
		defer res.Body.Close()

		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", res.StatusCode)
		}
		body, _ := io.ReadAll(res.Body)
		if !strings.Contains(string(body), "invalid 'timeout' parameter") {
			t.Errorf("expected timeout error message, got: %s", string(body))
		}
	})

	t.Run("timeout above maximum returns 400", func(t *testing.T) {
		router, _, _ := setupTest()

		res := makeRequest(router, "&timeout=7200")
		defer res.Body.Close()

		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", res.StatusCode)
		}
		body, _ := io.ReadAll(res.Body)
		if !strings.Contains(string(body), "invalid 'timeout' parameter") {
			t.Errorf("expected timeout error message, got: %s", string(body))
		}
	})
}
