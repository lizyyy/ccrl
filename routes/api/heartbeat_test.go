package api

import (
	"bytes"
	"context"
	"encoding/json"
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
	v1 "github.com/muety/wakapi/models/compat/wakatime/v1"
	routeutils "github.com/muety/wakapi/routes/utils"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestHeartbeatHandler_Options(t *testing.T) {
	config.Set(config.Empty())

	router := chi.NewRouter()
	apiRouter := chi.NewRouter()
	apiRouter.Use(middlewares.NewSharedDataMiddleware())
	router.Mount("/api", apiRouter)

	userServiceMock := new(mocks.UserServiceMock)
	heartbeatServiceMock := new(mocks.HeartbeatServiceMock)

	heartbeatHandler := NewHeartbeatApiHandler(userServiceMock, heartbeatServiceMock, nil)
	heartbeatHandler.RegisterRoutes(apiRouter)

	t.Run("when receiving cors preflight request", func(t *testing.T) {
		t.Run("should respond with anything allowed", func(t *testing.T) {
			rec := httptest.NewRecorder()

			req := httptest.NewRequest(http.MethodOptions, "/api/compat/wakatime/v1/users/current/heartbeats.bulk", nil)
			req.Header.Add("Access-Control-Request-Method", "POST")
			req.Header.Add("Origin", "https://wakapi.dev")

			router.ServeHTTP(rec, req)
			res := rec.Result()
			defer res.Body.Close()

			assert.Equal(t, http.StatusNoContent, res.StatusCode)
			assert.Equal(t, "*", res.Header.Get("Access-Control-Allow-Origin"))
			assert.Equal(t, "POST", res.Header.Get("Access-Control-Allow-Methods"))
		})
	})
}

func TestHeartbeatHandler_Post_Timeliness(t *testing.T) {
	cfg := config.Empty()
	cfg.App.HeartbeatMaxAge = "168h" // 7 days
	config.Set(cfg)

	userServiceMock := new(mocks.UserServiceMock)
	heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
	handler := NewHeartbeatApiHandler(userServiceMock, heartbeatServiceMock, nil)

	user := &models.User{ID: "testuser", HasData: true}

	t.Run("should only insert timely heartbeats", func(t *testing.T) {
		now := time.Now()
		timelyTime := now.Unix()
		untimelyTime := now.Add(-200 * time.Hour).Unix()

		body := fmt.Sprintf(`[{"entity": "timely.go", "time": %d}, {"entity": "untimely.go", "time": %d}]`, timelyTime, untimelyTime)
		req := httptest.NewRequest(http.MethodPost, "/heartbeats", bytes.NewBufferString(body))

		sharedData := config.NewSharedData()
		ctx := context.WithValue(req.Context(), config.KeySharedData, sharedData)
		req = req.WithContext(ctx)
		routeutils.SetPrincipal(req, user)

		rec := httptest.NewRecorder()

		// Expectation: only 1 heartbeat should be passed to InsertBatch
		heartbeatServiceMock.On("InsertBatch", mock.MatchedBy(func(hbs []*models.Heartbeat) bool {
			return len(hbs) == 1 && hbs[0].Entity == "timely.go"
		})).Return(nil)

		handler.Post(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)

		var response v1.HeartbeatResponseViewModel
		err := json.Unmarshal(rec.Body.Bytes(), &response)
		assert.NoError(t, err)
		assert.Equal(t, 2, len(response.Responses))

		// Check first heartbeat (timely) - should be 201
		assert.Equal(t, float64(http.StatusCreated), response.Responses[0][1])
		assert.Nil(t, response.Responses[0][0].(map[string]interface{})["error"])

		// Check second heartbeat (untimely) - should be 400
		assert.Equal(t, float64(http.StatusBadRequest), response.Responses[1][1])
		assert.Equal(t, "invalid heartbeat object", response.Responses[1][0].(map[string]interface{})["error"])

		heartbeatServiceMock.AssertExpectations(t)
	})
}

func Test_fillPlaceholders(t *testing.T) {
	heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
	heartbeatServiceMock.On("GetLatestByUser", mock.Anything).Return(&models.Heartbeat{
		Project: "project1",
	}, nil)

	heartbeatServiceMock.On("GetLatestByFilters", mock.Anything, mock.Anything).Return(&models.Heartbeat{
		Project:  "must not be used",
		Branch:   "replaced2",
		Language: "replaced3",
	}, nil)

	t.Run("when filling placeholders", func(t *testing.T) {
		t.Run("should replace project, language and branch properly", func(t *testing.T) {
			hb := &models.Heartbeat{
				Project:  "<<LAST_PROJECT>>",
				Branch:   "<<LAST_BRANCH>>",
				Language: "<<LAST_LANGUAGE>>",
			}
			hb = fillPlaceholders(hb, &models.User{}, heartbeatServiceMock)

			filters1 := heartbeatServiceMock.Calls[1].Arguments.Get(1).(*models.Filters)
			filters2 := heartbeatServiceMock.Calls[2].Arguments.Get(1).(*models.Filters)

			assert.Equal(t, len(heartbeatServiceMock.Calls), 3)
			assert.Equal(t, "project1", filters1.Project[0])
			assert.Equal(t, "project1", filters2.Project[0])
			assert.Equal(t, "project1", hb.Project)
			assert.Equal(t, "replaced2", hb.Branch)
			assert.Equal(t, "replaced3", hb.Language)
		})

		t.Run("should replace nothing if no placeholders given", func(t *testing.T) {
			hb := &models.Heartbeat{
				Project:  "project2",
				Branch:   "branch2",
				Language: "language2",
			}
			hb = fillPlaceholders(hb, &models.User{}, heartbeatServiceMock)
			assert.Equal(t, "project2", hb.Project)
			assert.Equal(t, "branch2", hb.Branch)
			assert.Equal(t, "language2", hb.Language)
		})

		t.Run("should clear placeholders without replacement for browsing heartbeats", func(t *testing.T) {
			hb := &models.Heartbeat{
				Project:  "<<LAST_PROJECT>>",
				Branch:   "<<LAST_BRANCH>>",
				Language: "<<LAST_LANGUAGE>>",
				Type:     "url",
			}
			hb = fillPlaceholders(hb, &models.User{}, heartbeatServiceMock)
			assert.Empty(t, hb.Project)
			assert.Empty(t, hb.Branch)
			assert.Empty(t, hb.Language)
		})
	})
}

func Test_fillPlaceholders_Regression(t *testing.T) {
	t.Run("should only resolve project without touching branch and language", func(t *testing.T) {
		srvMock := new(mocks.HeartbeatServiceMock)
		srvMock.On("GetLatestByUser", mock.Anything).Return(&models.Heartbeat{Project: "resolved-proj"}, nil)

		hb := &models.Heartbeat{
			Project:  "<<LAST_PROJECT>>",
			Branch:   "main",
			Language: "Go",
		}
		hb = fillPlaceholders(hb, &models.User{}, srvMock)

		assert.Equal(t, "resolved-proj", hb.Project)
		assert.Equal(t, "main", hb.Branch)
		assert.Equal(t, "Go", hb.Language)
		srvMock.AssertNumberOfCalls(t, "GetLatestByUser", 1)
		srvMock.AssertNotCalled(t, "GetLatestByFilters", mock.Anything, mock.Anything)
	})

	t.Run("should resolve language using already-resolved project as filter", func(t *testing.T) {
		srvMock := new(mocks.HeartbeatServiceMock)
		srvMock.On("GetLatestByUser", mock.Anything).Return(&models.Heartbeat{Project: "proj-A"}, nil)
		srvMock.On("GetLatestByFilters", mock.Anything, mock.Anything).Return(&models.Heartbeat{Language: "Rust"}, nil)

		hb := &models.Heartbeat{
			Project:  "<<LAST_PROJECT>>",
			Language: "<<LAST_LANGUAGE>>",
			Branch:   "dev",
		}
		hb = fillPlaceholders(hb, &models.User{}, srvMock)

		assert.Equal(t, "proj-A", hb.Project)
		assert.Equal(t, "Rust", hb.Language)
		assert.Equal(t, "dev", hb.Branch)

		// verify the filter passed to GetLatestByFilters uses the resolved project
		filters := srvMock.Calls[1].Arguments.Get(1).(*models.Filters)
		assert.Equal(t, "proj-A", filters.Project[0])
	})

	t.Run("should resolve branch using current project as filter when project is not a placeholder", func(t *testing.T) {
		srvMock := new(mocks.HeartbeatServiceMock)
		srvMock.On("GetLatestByFilters", mock.Anything, mock.Anything).Return(&models.Heartbeat{Branch: "feature-x"}, nil)

		hb := &models.Heartbeat{
			Project:  "my-project",
			Branch:   "<<LAST_BRANCH>>",
			Language: "Python",
		}
		hb = fillPlaceholders(hb, &models.User{}, srvMock)

		assert.Equal(t, "my-project", hb.Project)
		assert.Equal(t, "feature-x", hb.Branch)
		assert.Equal(t, "Python", hb.Language)
		srvMock.AssertNotCalled(t, "GetLatestByUser", mock.Anything)

		filters := srvMock.Calls[0].Arguments.Get(1).(*models.Filters)
		assert.Equal(t, "my-project", filters.Project[0])
	})

	t.Run("should clear placeholders for domain type heartbeats same as url type", func(t *testing.T) {
		srvMock := new(mocks.HeartbeatServiceMock)
		// these should never be called for domain type
		srvMock.On("GetLatestByUser", mock.Anything).Return(&models.Heartbeat{Project: "should-not-appear"}, nil)

		hb := &models.Heartbeat{
			Project:  "<<LAST_PROJECT>>",
			Branch:   "<<LAST_BRANCH>>",
			Language: "<<LAST_LANGUAGE>>",
			Type:     "domain",
		}
		hb = fillPlaceholders(hb, &models.User{}, srvMock)

		assert.Empty(t, hb.Project)
		assert.Empty(t, hb.Branch)
		assert.Empty(t, hb.Language)
		srvMock.AssertNotCalled(t, "GetLatestByUser", mock.Anything)
		srvMock.AssertNotCalled(t, "GetLatestByFilters", mock.Anything, mock.Anything)
	})

	t.Run("should clear placeholders to empty when db returns nil", func(t *testing.T) {
		srvMock := new(mocks.HeartbeatServiceMock)
		srvMock.On("GetLatestByUser", mock.Anything).Return((*models.Heartbeat)(nil), nil)
		srvMock.On("GetLatestByFilters", mock.Anything, mock.Anything).Return((*models.Heartbeat)(nil), nil)

		hb := &models.Heartbeat{
			Project:  "<<LAST_PROJECT>>",
			Branch:   "<<LAST_BRANCH>>",
			Language: "<<LAST_LANGUAGE>>",
		}
		hb = fillPlaceholders(hb, &models.User{}, srvMock)

		assert.Empty(t, hb.Project)
		assert.Empty(t, hb.Branch)
		assert.Empty(t, hb.Language)
	})
}

func TestHeartbeatHandler_Post_FieldOverrides(t *testing.T) {
	cfg := config.Empty()
	cfg.App.HeartbeatMaxAge = "168h"
	config.Set(cfg)

	user := &models.User{ID: "testuser", HasData: true}
	now := time.Now()

	t.Run("should use header User-Agent and X-Machine-Name as defaults", func(t *testing.T) {
		heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
		userServiceMock := new(mocks.UserServiceMock)
		handler := NewHeartbeatApiHandler(userServiceMock, heartbeatServiceMock, nil)

		body := fmt.Sprintf(`[{"entity": "file.go", "type": "file", "time": %d}]`, now.Unix())
		req := httptest.NewRequest(http.MethodPost, "/heartbeats", bytes.NewBufferString(body))
		req.Header.Set("User-Agent", "wakatime/13.0.7 (Linux-4.15.0-96-generic-x86_64-with-glibc2.4) Python3.8.0.final.0 GoLand/2019.3.4 GoLand-wakatime/11.0.1")
		req.Header.Set("X-Machine-Name", "header-machine")

		sharedData := config.NewSharedData()
		ctx := context.WithValue(req.Context(), config.KeySharedData, sharedData)
		req = req.WithContext(ctx)
		routeutils.SetPrincipal(req, user)

		heartbeatServiceMock.On("InsertBatch", mock.MatchedBy(func(hbs []*models.Heartbeat) bool {
			if len(hbs) != 1 {
				return false
			}
			hb := hbs[0]
			return hb.Machine == "header-machine" &&
				hb.OperatingSystem == "Linux" &&
				hb.Editor == "GoLand" &&
				hb.UserAgent == "wakatime/13.0.7 (Linux-4.15.0-96-generic-x86_64-with-glibc2.4) Python3.8.0.final.0 GoLand/2019.3.4 GoLand-wakatime/11.0.1"
		})).Return(nil)

		rec := httptest.NewRecorder()
		handler.Post(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		heartbeatServiceMock.AssertExpectations(t)
	})

	t.Run("should override User-Agent from heartbeat body user_agent field", func(t *testing.T) {
		heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
		userServiceMock := new(mocks.UserServiceMock)
		handler := NewHeartbeatApiHandler(userServiceMock, heartbeatServiceMock, nil)

		hbUA := "wakatime/v1.18.11 (darwin-21.0.0-arm64) go1.16.7 vscode/1.60.0 vscode-wakatime/1.0.2"
		body := fmt.Sprintf(`[{"entity": "main.rs", "type": "file", "time": %d, "user_agent": %q}]`, now.Unix(), hbUA)
		req := httptest.NewRequest(http.MethodPost, "/heartbeats", bytes.NewBufferString(body))
		req.Header.Set("User-Agent", "wakatime/13.0.7 (Linux-4.15.0-96-generic-x86_64-with-glibc2.4) Python3.8.0.final.0 GoLand/2019.3.4 GoLand-wakatime/11.0.1")
		req.Header.Set("X-Machine-Name", "header-machine")

		sharedData := config.NewSharedData()
		ctx := context.WithValue(req.Context(), config.KeySharedData, sharedData)
		req = req.WithContext(ctx)
		routeutils.SetPrincipal(req, user)

		heartbeatServiceMock.On("InsertBatch", mock.MatchedBy(func(hbs []*models.Heartbeat) bool {
			if len(hbs) != 1 {
				return false
			}
			hb := hbs[0]
			return hb.UserAgent == hbUA &&
				hb.Editor == "vscode" &&
				hb.OperatingSystem == "Macos" &&
				hb.Machine == "header-machine" // machine not overridden in this case
		})).Return(nil)

		rec := httptest.NewRecorder()
		handler.Post(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		heartbeatServiceMock.AssertExpectations(t)
	})

	t.Run("should override X-Machine-Name from heartbeat body machine field", func(t *testing.T) {
		heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
		userServiceMock := new(mocks.UserServiceMock)
		handler := NewHeartbeatApiHandler(userServiceMock, heartbeatServiceMock, nil)

		body := fmt.Sprintf(`[{"entity": "app.py", "type": "file", "time": %d, "machine": "hb-machine"}]`, now.Unix())
		req := httptest.NewRequest(http.MethodPost, "/heartbeats", bytes.NewBufferString(body))
		req.Header.Set("User-Agent", "wakatime/13.0.7 (Linux-4.15.0-96-generic-x86_64-with-glibc2.4) Python3.8.0.final.0 GoLand/2019.3.4 GoLand-wakatime/11.0.1")
		req.Header.Set("X-Machine-Name", "header-machine")

		sharedData := config.NewSharedData()
		ctx := context.WithValue(req.Context(), config.KeySharedData, sharedData)
		req = req.WithContext(ctx)
		routeutils.SetPrincipal(req, user)

		heartbeatServiceMock.On("InsertBatch", mock.MatchedBy(func(hbs []*models.Heartbeat) bool {
			if len(hbs) != 1 {
				return false
			}
			hb := hbs[0]
			return hb.Machine == "hb-machine" &&
				hb.OperatingSystem == "Linux" &&
				hb.Editor == "GoLand"
		})).Return(nil)

		rec := httptest.NewRecorder()
		handler.Post(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		heartbeatServiceMock.AssertExpectations(t)
	})

	t.Run("should apply overrides independently per heartbeat in a batch", func(t *testing.T) {
		heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
		userServiceMock := new(mocks.UserServiceMock)
		handler := NewHeartbeatApiHandler(userServiceMock, heartbeatServiceMock, nil)

		hbUA := "wakatime/v1.18.11 (darwin-21.0.0-arm64) go1.16.7 vscode/1.60.0 vscode-wakatime/1.0.2"
		body := fmt.Sprintf(`[
			{"entity": "a.go", "type": "file", "time": %d, "user_agent": %q, "machine": "custom-machine"},
			{"entity": "b.go", "type": "file", "time": %d}
		]`, now.Unix(), hbUA, now.Unix())
		req := httptest.NewRequest(http.MethodPost, "/heartbeats", bytes.NewBufferString(body))
		req.Header.Set("User-Agent", "wakatime/13.0.7 (Linux-4.15.0-96-generic-x86_64-with-glibc2.4) Python3.8.0.final.0 GoLand/2019.3.4 GoLand-wakatime/11.0.1")
		req.Header.Set("X-Machine-Name", "header-machine")

		sharedData := config.NewSharedData()
		ctx := context.WithValue(req.Context(), config.KeySharedData, sharedData)
		req = req.WithContext(ctx)
		routeutils.SetPrincipal(req, user)

		heartbeatServiceMock.On("InsertBatch", mock.MatchedBy(func(hbs []*models.Heartbeat) bool {
			if len(hbs) != 2 {
				return false
			}
			// first heartbeat: overridden user_agent and machine
			a := hbs[0]
			if a.UserAgent != hbUA || a.Editor != "vscode" || a.OperatingSystem != "Macos" || a.Machine != "custom-machine" {
				return false
			}
			// second heartbeat: uses header defaults
			b := hbs[1]
			return b.OperatingSystem == "Linux" && b.Editor == "GoLand" && b.Machine == "header-machine"
		})).Return(nil)

		rec := httptest.NewRecorder()
		handler.Post(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		heartbeatServiceMock.AssertExpectations(t)
	})
}
