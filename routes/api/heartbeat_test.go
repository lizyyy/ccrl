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

		t.Run("should clear placeholders without replacement for browsing heartbeats (url type)", func(t *testing.T) {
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

		t.Run("should clear placeholders without replacement for browsing heartbeats (domain type)", func(t *testing.T) {
			hb := &models.Heartbeat{
				Project:  "<<LAST_PROJECT>>",
				Branch:   "<<LAST_BRANCH>>",
				Language: "<<LAST_LANGUAGE>>",
				Type:     "domain",
			}
			hb = fillPlaceholders(hb, &models.User{}, heartbeatServiceMock)
			assert.Empty(t, hb.Project)
			assert.Empty(t, hb.Branch)
			assert.Empty(t, hb.Language)
		})

		t.Run("should clear unresolved placeholders when service returns nil", func(t *testing.T) {
			mock := new(mocks.HeartbeatServiceMock)
			mock.On("GetLatestByUser", mock.Anything).Return(nil, fmt.Errorf("no heartbeat"))
			mock.On("GetLatestByFilters", mock.Anything, mock.Anything).Return(nil, fmt.Errorf("no heartbeat"))

			hb := &models.Heartbeat{
				Project:  "<<LAST_PROJECT>>",
				Branch:   "<<LAST_BRANCH>>",
				Language: "<<LAST_LANGUAGE>>",
			}
			hb = fillPlaceholders(hb, &models.User{}, mock)
			assert.Empty(t, hb.Project)
			assert.Empty(t, hb.Branch)
			assert.Empty(t, hb.Language)
		})
	})
}

func Test_fillPlaceholders_LanguageOnly(t *testing.T) {
	heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
	heartbeatServiceMock.On("GetLatestByFilters", mock.Anything, mock.MatchedBy(func(f *models.Filters) bool {
		return f.Project[0] == "myproject"
	})).Return(&models.Heartbeat{
		Language: "Go",
	}, nil)

	t.Run("when only language is a placeholder", func(t *testing.T) {
		t.Run("should resolve language from latest heartbeat of the given project", func(t *testing.T) {
			hb := &models.Heartbeat{
				Project:  "myproject",
				Branch:   "main",
				Language: "<<LAST_LANGUAGE>>",
			}
			hb = fillPlaceholders(hb, &models.User{}, heartbeatServiceMock)

			assert.Equal(t, "myproject", hb.Project)
			assert.Equal(t, "main", hb.Branch)
			assert.Equal(t, "Go", hb.Language)
		})
	})
}

func Test_fillPlaceholders_BranchOnly(t *testing.T) {
	heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
	heartbeatServiceMock.On("GetLatestByFilters", mock.Anything, mock.MatchedBy(func(f *models.Filters) bool {
		return f.Project[0] == "myproject"
	})).Return(&models.Heartbeat{
		Branch: "feature-x",
	}, nil)

	t.Run("when only branch is a placeholder", func(t *testing.T) {
		t.Run("should resolve branch from latest heartbeat of the given project", func(t *testing.T) {
			hb := &models.Heartbeat{
				Project:  "myproject",
				Branch:   "<<LAST_BRANCH>>",
				Language: "Python",
			}
			hb = fillPlaceholders(hb, &models.User{}, heartbeatServiceMock)

			assert.Equal(t, "myproject", hb.Project)
			assert.Equal(t, "feature-x", hb.Branch)
			assert.Equal(t, "Python", hb.Language)
		})
	})
}

func Test_fillPlaceholders_ProjectOnly(t *testing.T) {
	heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
	heartbeatServiceMock.On("GetLatestByUser", mock.Anything).Return(&models.Heartbeat{
		Project: "resolved-project",
	}, nil)

	t.Run("when only project is a placeholder", func(t *testing.T) {
		t.Run("should resolve project without querying filters", func(t *testing.T) {
			hb := &models.Heartbeat{
				Project:  "<<LAST_PROJECT>>",
				Branch:   "main",
				Language: "Go",
			}
			hb = fillPlaceholders(hb, &models.User{}, heartbeatServiceMock)

			assert.Equal(t, "resolved-project", hb.Project)
			assert.Equal(t, "main", hb.Branch)
			assert.Equal(t, "Go", hb.Language)
			// Only GetLatestByUser should be called, not GetLatestByFilters
			assert.Equal(t, 1, len(heartbeatServiceMock.Calls))
			assert.Equal(t, "GetLatestByUser", heartbeatServiceMock.Calls[0].Method)
		})
	})
}

func TestHeartbeatHandler_Post_UserAgentOverride(t *testing.T) {
	cfg := config.Empty()
	cfg.App.HeartbeatMaxAge = "168h"
	config.Set(cfg)

	userServiceMock := new(mocks.UserServiceMock)
	heartbeatServiceMock := new(mocks.HeartbeatServiceMock)
	handler := NewHeartbeatApiHandler(userServiceMock, heartbeatServiceMock, nil)

	user := &models.User{ID: "testuser", HasData: true}

	t.Run("heartbeat body user_agent should override request User-Agent header", func(t *testing.T) {
		now := time.Now().Unix()
		body := fmt.Sprintf(`{"entity": "test.go", "time": %d, "type": "file", "user_agent": "wakatime/v1.0.0 (linux) vscode/1.50.0"}`, now)
		req := httptest.NewRequest(http.MethodPost, "/heartbeats", bytes.NewBufferString(body))
		req.Header.Set("User-Agent", "wakatime/v2.0.0 (darwin) emacs/28.0")
		req.Header.Set("X-Machine-Name", "header-machine")

		sharedData := config.NewSharedData()
		ctx := context.WithValue(req.Context(), config.KeySharedData, sharedData)
		req = req.WithContext(ctx)
		routeutils.SetPrincipal(req, user)

		rec := httptest.NewRecorder()

		heartbeatServiceMock.On("InsertBatch", mock.MatchedBy(func(hbs []*models.Heartbeat) bool {
			return len(hbs) == 1 &&
				hbs[0].UserAgent == "wakatime/v1.0.0 (linux) vscode/1.50.0" &&
				hbs[0].OperatingSystem == "linux" &&
				hbs[0].Editor == "vscode" &&
				hbs[0].Machine == "header-machine"
		})).Return(nil).Once()

		handler.Post(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		heartbeatServiceMock.AssertExpectations(t)
	})

	t.Run("heartbeat body machine should override X-Machine-Name header", func(t *testing.T) {
		now := time.Now().Unix()
		body := fmt.Sprintf(`{"entity": "test.go", "time": %d, "type": "file", "machine": "body-machine"}`, now)
		req := httptest.NewRequest(http.MethodPost, "/heartbeats", bytes.NewBufferString(body))
		req.Header.Set("User-Agent", "wakatime/v1.0.0 (linux) vscode/1.50.0")
		req.Header.Set("X-Machine-Name", "header-machine")

		sharedData := config.NewSharedData()
		ctx := context.WithValue(req.Context(), config.KeySharedData, sharedData)
		req = req.WithContext(ctx)
		routeutils.SetPrincipal(req, user)

		rec := httptest.NewRecorder()

		heartbeatServiceMock.On("InsertBatch", mock.MatchedBy(func(hbs []*models.Heartbeat) bool {
			return len(hbs) == 1 &&
				hbs[0].Machine == "body-machine" &&
				hbs[0].OperatingSystem == "linux" &&
				hbs[0].Editor == "vscode"
		})).Return(nil).Once()

		handler.Post(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		heartbeatServiceMock.AssertExpectations(t)
	})

	t.Run("request headers should be used when heartbeat fields are empty", func(t *testing.T) {
		now := time.Now().Unix()
		body := fmt.Sprintf(`{"entity": "test.go", "time": %d, "type": "file"}`, now)
		req := httptest.NewRequest(http.MethodPost, "/heartbeats", bytes.NewBufferString(body))
		req.Header.Set("User-Agent", "wakatime/v1.0.0 (darwin) emacs/28.0")
		req.Header.Set("X-Machine-Name", "header-machine")

		sharedData := config.NewSharedData()
		ctx := context.WithValue(req.Context(), config.KeySharedData, sharedData)
		req = req.WithContext(ctx)
		routeutils.SetPrincipal(req, user)

		rec := httptest.NewRecorder()

		heartbeatServiceMock.On("InsertBatch", mock.MatchedBy(func(hbs []*models.Heartbeat) bool {
			return len(hbs) == 1 &&
				hbs[0].UserAgent == "wakatime/v1.0.0 (darwin) emacs/28.0" &&
				hbs[0].OperatingSystem == "macos" &&
				hbs[0].Editor == "emacs" &&
				hbs[0].Machine == "header-machine"
		})).Return(nil).Once()

		handler.Post(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		heartbeatServiceMock.AssertExpectations(t)
	})
}
