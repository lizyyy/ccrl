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

func newTestSummary() *models.Summary {
	return &models.Summary{
		UserID:   "AdminUser",
		FromTime: models.CustomTime(time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)),
		ToTime:   models.CustomTime(time.Date(2023, 1, 1, 23, 59, 59, 0, time.UTC)),
		Projects: []*models.SummaryItem{
			{Type: models.SummaryProject, Key: "wakapi", Total: 1200}, // 20 min in seconds
		},
		Languages: []*models.SummaryItem{
			{Type: models.SummaryLanguage, Key: "Go", Total: 1200},
		},
		Editors: []*models.SummaryItem{
			{Type: models.SummaryEditor, Key: "VSCode", Total: 1200},
		},
		OperatingSystems: []*models.SummaryItem{
			{Type: models.SummaryOS, Key: "Linux", Total: 1200},
		},
		Machines: []*models.SummaryItem{
			{Type: models.SummaryMachine, Key: "desktop", Total: 1200},
		},
		Categories: []*models.SummaryItem{
			{Type: models.SummaryCategory, Key: "coding", Total: 900},   // 15 min
			{Type: models.SummaryCategory, Key: "browsing", Total: 300}, // 5 min
		},
	}
}

func setupSummariesTestRouter() (chi.Router, *mocks.SummaryServiceMock) {
	config.Set(config.Empty())

	router := chi.NewRouter()
	apiRouter := chi.NewRouter()
	apiRouter.Use(middlewares.NewSharedDataMiddleware())
	router.Mount("/api", apiRouter)

	userServiceMock := new(mocks.UserServiceMock)
	userServiceMock.On("GetUserById", "AdminUser").Return(adminUser, nil)
	userServiceMock.On("GetUserByKey", "admin-user-api-key", false).Return(adminUser, nil)

	summaryServiceMock := new(mocks.SummaryServiceMock)
	summaryServiceMock.On("Aliased",
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
	).Return(newTestSummary(), nil)

	handler := NewSummariesHandler(userServiceMock, summaryServiceMock)
	handler.RegisterRoutes(apiRouter)

	return router, summaryServiceMock
}

func TestSummariesHandler_Get(t *testing.T) {
	t.Run("writes_only=true should filter out non-coding categories", func(t *testing.T) {
		router, _ := setupSummariesTestRouter()
		rec := httptest.NewRecorder()

		req := httptest.NewRequest(http.MethodGet,
			"/api/compat/wakatime/v1/users/{user}/summaries?start=2023-01-01&end=2023-01-01&writes_only=true", nil)
		req = withUrlParam(req, "user", "AdminUser")
		req.Header.Add("Authorization",
			fmt.Sprintf("Bearer %s", base64.StdEncoding.EncodeToString([]byte(adminUser.ApiKey))))

		router.ServeHTTP(rec, req)
		res := rec.Result()
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			t.Fatalf("expected status 200, got %d", res.StatusCode)
		}

		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
		body := string(data)

		if !strings.Contains(body, `"name":"coding"`) {
			t.Error("expected response to contain coding category")
		}
		if strings.Contains(body, `"name":"browsing"`) {
			t.Error("expected response to NOT contain browsing category")
		}
		// After writes_only filtering: 900s coding out of 1200s total → scaled to 900s total
		// FmtWakatimeDuration(900s) = "0 hrs 15 mins"
		if !strings.Contains(body, "0 hrs 15 mins") {
			t.Errorf("expected cumulative total of '0 hrs 15 mins', got: %s", body)
		}
	})

	t.Run("writes_only=false should return all categories", func(t *testing.T) {
		router, _ := setupSummariesTestRouter()
		rec := httptest.NewRecorder()

		req := httptest.NewRequest(http.MethodGet,
			"/api/compat/wakatime/v1/users/{user}/summaries?start=2023-01-01&end=2023-01-01&writes_only=false", nil)
		req = withUrlParam(req, "user", "AdminUser")
		req.Header.Add("Authorization",
			fmt.Sprintf("Bearer %s", base64.StdEncoding.EncodeToString([]byte(adminUser.ApiKey))))

		router.ServeHTTP(rec, req)
		res := rec.Result()
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			t.Fatalf("expected status 200, got %d", res.StatusCode)
		}

		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
		body := string(data)

		if !strings.Contains(body, `"name":"coding"`) {
			t.Error("expected response to contain coding category")
		}
		if !strings.Contains(body, `"name":"browsing"`) {
			t.Error("expected response to contain browsing category")
		}
		// Without writes_only: 1200s total → "0 hrs 20 mins"
		if !strings.Contains(body, "0 hrs 20 mins") {
			t.Errorf("expected cumulative total of '0 hrs 20 mins', got: %s", body)
		}
	})

	t.Run("no writes_only param should return all categories", func(t *testing.T) {
		router, _ := setupSummariesTestRouter()
		rec := httptest.NewRecorder()

		req := httptest.NewRequest(http.MethodGet,
			"/api/compat/wakatime/v1/users/{user}/summaries?start=2023-01-01&end=2023-01-01", nil)
		req = withUrlParam(req, "user", "AdminUser")
		req.Header.Add("Authorization",
			fmt.Sprintf("Bearer %s", base64.StdEncoding.EncodeToString([]byte(adminUser.ApiKey))))

		router.ServeHTTP(rec, req)
		res := rec.Result()
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			t.Fatalf("expected status 200, got %d", res.StatusCode)
		}

		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
		body := string(data)

		if !strings.Contains(body, `"name":"coding"`) {
			t.Error("expected response to contain coding category")
		}
		if !strings.Contains(body, `"name":"browsing"`) {
			t.Error("expected response to contain browsing category")
		}
	})

	t.Run("writes_only=1 should also enable writes-only mode", func(t *testing.T) {
		router, _ := setupSummariesTestRouter()
		rec := httptest.NewRecorder()

		req := httptest.NewRequest(http.MethodGet,
			"/api/compat/wakatime/v1/users/{user}/summaries?start=2023-01-01&end=2023-01-01&writes_only=1", nil)
		req = withUrlParam(req, "user", "AdminUser")
		req.Header.Add("Authorization",
			fmt.Sprintf("Bearer %s", base64.StdEncoding.EncodeToString([]byte(adminUser.ApiKey))))

		router.ServeHTTP(rec, req)
		res := rec.Result()
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			t.Fatalf("expected status 200, got %d", res.StatusCode)
		}

		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
		body := string(data)

		if !strings.Contains(body, `"name":"coding"`) {
			t.Error("expected response to contain coding category")
		}
		if strings.Contains(body, `"name":"browsing"`) {
			t.Error("expected response to NOT contain browsing category when writes_only=1")
		}
	})
}
