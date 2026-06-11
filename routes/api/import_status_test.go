package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/middlewares"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	routeutils "github.com/muety/wakapi/routes/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestImportStatusHandler_Get(t *testing.T) {
	cfg := config.Empty()
	cfg.Env = "production"
	config.Set(cfg)

	userServiceMock := new(mocks.UserServiceMock)
	importStatusServiceMock := new(mocks.ImportStatusServiceMock)

	handler := NewImportStatusApiHandler(userServiceMock, importStatusServiceMock)

	user := &models.User{ID: "testuser", WakatimeApiKey: "secret-key-abc"}

	// Helper to create an authenticated request and call the handler directly
	// (mirrors the approach in heartbeat_test.go).
	callHandlerAuthenticated := func(t *testing.T) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/import/status", nil)

		sharedData := config.NewSharedData()
		ctx := context.WithValue(req.Context(), config.KeySharedData, sharedData)
		req = req.WithContext(ctx)
		routeutils.SetPrincipal(req, user)

		handler.Get(rec, req)
		return rec
	}

	t.Run("when unauthenticated", func(t *testing.T) {
		t.Run("should return 401", func(t *testing.T) {
			// Use the full router so the auth middleware runs
			router := chi.NewRouter()
			apiRouter := chi.NewRouter()
			apiRouter.Use(middlewares.NewSharedDataMiddleware())
			router.Mount("/api", apiRouter)
			handler.RegisterRoutes(apiRouter)

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/import/status", nil)

			router.ServeHTTP(rec, req)
			res := rec.Result()
			defer res.Body.Close()

			assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
		})
	})

	t.Run("when authenticated and imports are allowed", func(t *testing.T) {
		t.Run("should return 200 with can_import=true", func(t *testing.T) {
			expected := &models.ImportStatus{
				CanImport:  true,
				ReasonCode: "ok",
				Reason:     "import is allowed",
			}
			importStatusServiceMock.On("GetImportStatus", mock.MatchedBy(func(u *models.User) bool {
				return u.ID == "testuser"
			})).Return(expected, nil).Once()

			rec := callHandlerAuthenticated(t)
			res := rec.Result()
			defer res.Body.Close()

			assert.Equal(t, http.StatusOK, res.StatusCode)

			var status models.ImportStatus
			err := json.NewDecoder(res.Body).Decode(&status)
			assert.NoError(t, err)
			assert.True(t, status.CanImport)
			assert.Equal(t, "ok", status.ReasonCode)
		})
	})

	t.Run("when imports are disabled", func(t *testing.T) {
		t.Run("should return 200 with imports_disabled", func(t *testing.T) {
			expected := &models.ImportStatus{
				CanImport:  false,
				ReasonCode: "imports_disabled",
				Reason:     "imports are disabled on this server",
			}
			importStatusServiceMock.On("GetImportStatus", mock.Anything).Return(expected, nil).Once()

			rec := callHandlerAuthenticated(t)
			res := rec.Result()
			defer res.Body.Close()

			assert.Equal(t, http.StatusOK, res.StatusCode)

			var status models.ImportStatus
			err := json.NewDecoder(res.Body).Decode(&status)
			assert.NoError(t, err)
			assert.False(t, status.CanImport)
			assert.Equal(t, "imports_disabled", status.ReasonCode)
		})
	})

	t.Run("when backoff is active", func(t *testing.T) {
		t.Run("should return 200 with backoff and wait_seconds", func(t *testing.T) {
			expected := &models.ImportStatus{
				CanImport:   false,
				ReasonCode:  "backoff",
				Reason:      "you are only allowed to request an import every 5 minutes",
				WaitSeconds: 180,
			}
			importStatusServiceMock.On("GetImportStatus", mock.Anything).Return(expected, nil).Once()

			rec := callHandlerAuthenticated(t)
			res := rec.Result()
			defer res.Body.Close()

			assert.Equal(t, http.StatusOK, res.StatusCode)

			var status models.ImportStatus
			err := json.NewDecoder(res.Body).Decode(&status)
			assert.NoError(t, err)
			assert.False(t, status.CanImport)
			assert.Equal(t, "backoff", status.ReasonCode)
			assert.Equal(t, int64(180), status.WaitSeconds)
		})
	})

	t.Run("response does not expose api key", func(t *testing.T) {
		t.Run("should not contain the api key in the response body", func(t *testing.T) {
			expected := &models.ImportStatus{
				CanImport:  true,
				ReasonCode: "ok",
				Reason:     "import is allowed",
			}
			importStatusServiceMock.On("GetImportStatus", mock.Anything).Return(expected, nil).Once()

			rec := callHandlerAuthenticated(t)
			res := rec.Result()
			defer res.Body.Close()

			assert.Equal(t, http.StatusOK, res.StatusCode)
			body := rec.Body.String()
			assert.NotContains(t, body, "secret-key-abc")

			// Also verify the struct has no API key field
			var raw map[string]interface{}
			_ = json.Unmarshal([]byte(body), &raw)
			_, hasApiKey := raw["wakatime_api_key"]
			assert.False(t, hasApiKey, "response must not contain any API key field")
			_, hasApiKey2 := raw["api_key"]
			assert.False(t, hasApiKey2, "response must not contain any api_key field")
		})
	})
}
