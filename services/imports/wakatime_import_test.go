package imports

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
	wakatime "github.com/muety/wakapi/models/compat/wakatime/v1"
	"github.com/stretchr/testify/assert"
)

const testChannelTimeout = 20 * time.Second

// drainWithTimeout reads all heartbeats from ch until it is closed or the timeout fires.
// Returns heartbeat count and whether the channel was closed.
func drainWithTimeout(t *testing.T, ch <-chan *models.Heartbeat, timeout time.Duration) (int, bool) {
	t.Helper()
	count := 0
	timer := time.After(timeout)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return count, true
			}
			count++
		case <-timer:
			return count, false
		}
	}
}

func initTestConfig(t *testing.T) {
	t.Helper()
	c := config.Empty()
	c.Server.PublicNetUrl, _ = url.Parse("https://wakapi.dev")
	config.Set(c)
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// mockWakatimeServer routes requests by URL path suffix.
// Unmatched paths get 500.
func mockWakatimeServer(t *testing.T, handlers map[string]http.HandlerFunc) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for suffix, handler := range handlers {
			if strings.HasSuffix(r.URL.Path, suffix) {
				handler(w, r)
				return
			}
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
}

// --- handler factories ---

func allTimeHandler(startDate, endDate string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]interface{}{
			"data": map[string]interface{}{
				"total_seconds": 3600,
				"is_up_to_date": true,
				"range": map[string]interface{}{
					"start":      startDate,
					"end":        endDate,
					"start_date": startDate,
					"end_date":   endDate,
				},
			},
		})
	}
}

func userAgentsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, wakatime.UserAgentsViewModel{
			Data:       []*wakatime.UserAgentEntry{{Id: "ua-1", Editor: "VS Code", Os: "Linux", Value: "wakatime/v1"}},
			TotalPages: 1,
		})
	}
}

func machineNamesHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, wakatime.MachineViewModel{
			Data:       []*wakatime.MachineEntry{{Id: "machine-1", Value: "my-laptop"}},
			TotalPages: 1,
		})
	}
}

func heartbeatsHandler(n int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		entries := make([]*wakatime.HeartbeatEntry, n)
		for i := 0; i < n; i++ {
			entries[i] = &wakatime.HeartbeatEntry{
				Id:            fmt.Sprintf("hb-%d", i),
				Entity:        "/path/to/file.go",
				Type:          "file",
				Category:      "coding",
				Project:       "test-project",
				Language:      "Go",
				Time:          float64(time.Now().Unix()),
				UserAgentId:   "ua-1",
				MachineNameId: "machine-1",
			}
		}
		writeJSON(w, wakatime.HeartbeatsViewModel{Data: entries})
	}
}

func errHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// ==================== Heartbeats Importer Tests ====================

// Test: fetchRange fails -> channel must close (not hang)
func TestHeartbeatsImport_FetchRangeError_ChannelCloses(t *testing.T) {
	initTestConfig(t)
	srv := mockWakatimeServer(t, map[string]http.HandlerFunc{
		config.WakatimeApiAllTimeUrl: errHandler(),
	})
	defer srv.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	user := &models.User{ID: "test-user", WakatimeApiUrl: srv.URL}

	now := time.Now()
	ch, err := importer.Import(user, now.AddDate(0, 0, -1), now.AddDate(0, 0, 1))
	assert.NoError(t, err)

	count, closed := drainWithTimeout(t, ch, testChannelTimeout)
	assert.True(t, closed, "channel should close after fetchRange error")
	assert.Equal(t, 0, count)
}

// Test: fetchUserAgents fails with wakatime.com URL -> channel must close
func TestHeartbeatsImport_UserAgentError_WakaTime_ChannelCloses(t *testing.T) {
	initTestConfig(t)
	today := time.Now().Format(config.SimpleDateFormat)
	srv := mockWakatimeServer(t, map[string]http.HandlerFunc{
		config.WakatimeApiAllTimeUrl:    allTimeHandler(today, today),
		config.WakatimeApiUserAgentsUrl: errHandler(),
	})
	defer srv.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	// embed "wakatime.com" in path to trigger mandatory user-agent requirement
	user := &models.User{ID: "test-user", WakatimeApiUrl: srv.URL + "/wakatime.com"}

	now := time.Now()
	ch, err := importer.Import(user, now.AddDate(0, 0, -1), now.AddDate(0, 0, 1))
	assert.NoError(t, err)

	count, closed := drainWithTimeout(t, ch, testChannelTimeout)
	assert.True(t, closed, "channel should close after user agent error on wakatime.com")
	assert.Equal(t, 0, count)
}

// Test: fetchUserAgents fails with Wakapi URL -> import continues (non-mandatory)
func TestHeartbeatsImport_UserAgentError_Wakapi_Continues(t *testing.T) {
	initTestConfig(t)
	today := time.Now().Format(config.SimpleDateFormat)
	srv := mockWakatimeServer(t, map[string]http.HandlerFunc{
		config.WakatimeApiAllTimeUrl:      allTimeHandler(today, today),
		config.WakatimeApiUserAgentsUrl:   errHandler(),
		config.WakatimeApiMachineNamesUrl: machineNamesHandler(),
		config.WakatimeApiHeartbeatsUrl:   heartbeatsHandler(2),
	})
	defer srv.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	// no "wakatime.com" in URL -> Wakapi self-hosted behavior
	user := &models.User{ID: "test-user", WakatimeApiUrl: srv.URL}

	now := time.Now()
	ch, err := importer.Import(user, now.AddDate(0, 0, -1), now.AddDate(0, 0, 1))
	assert.NoError(t, err)

	count, closed := drainWithTimeout(t, ch, testChannelTimeout)
	assert.True(t, closed, "channel should close normally for Wakapi")
	assert.Greater(t, count, 0, "should receive heartbeats despite user agent fetch failure in Wakapi mode")
}

// Test: fetchMachineNames fails with wakatime.com URL -> channel must close
func TestHeartbeatsImport_MachineNamesError_WakaTime_ChannelCloses(t *testing.T) {
	initTestConfig(t)
	today := time.Now().Format(config.SimpleDateFormat)
	srv := mockWakatimeServer(t, map[string]http.HandlerFunc{
		config.WakatimeApiAllTimeUrl:      allTimeHandler(today, today),
		config.WakatimeApiUserAgentsUrl:   userAgentsHandler(),
		config.WakatimeApiMachineNamesUrl: errHandler(),
	})
	defer srv.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	user := &models.User{ID: "test-user", WakatimeApiUrl: srv.URL + "/wakatime.com"}

	now := time.Now()
	ch, err := importer.Import(user, now.AddDate(0, 0, -1), now.AddDate(0, 0, 1))
	assert.NoError(t, err)

	count, closed := drainWithTimeout(t, ch, testChannelTimeout)
	assert.True(t, closed, "channel should close after machine names error on wakatime.com")
	assert.Equal(t, 0, count)
}

// Test: all endpoints healthy -> heartbeats delivered, channel closes
func TestHeartbeatsImport_Success(t *testing.T) {
	initTestConfig(t)
	today := time.Now().Format(config.SimpleDateFormat)
	srv := mockWakatimeServer(t, map[string]http.HandlerFunc{
		config.WakatimeApiAllTimeUrl:      allTimeHandler(today, today),
		config.WakatimeApiUserAgentsUrl:   userAgentsHandler(),
		config.WakatimeApiMachineNamesUrl: machineNamesHandler(),
		config.WakatimeApiHeartbeatsUrl:   heartbeatsHandler(3),
	})
	defer srv.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	user := &models.User{ID: "test-user", WakatimeApiUrl: srv.URL}

	now := time.Now()
	ch, err := importer.Import(user, now.AddDate(0, 0, -1), now.AddDate(0, 0, 1))
	assert.NoError(t, err)

	count, closed := drainWithTimeout(t, ch, testChannelTimeout)
	assert.True(t, closed, "channel should close after all heartbeats sent")
	assert.Equal(t, 3, count)
}

// ==================== Dump Importer Tests ====================

// Test: initial POST to request dump fails -> returns error (no channel leak)
func TestDumpImport_InitialPostError_ReturnsError(t *testing.T) {
	initTestConfig(t)
	srv := mockWakatimeServer(t, map[string]http.HandlerFunc{
		config.WakatimeApiDataDumpUrl: errHandler(),
	})
	defer srv.Close()

	importer := &WakatimeDumpImporter{
		apiKey:     "test-key",
		httpClient: &http.Client{Timeout: 10 * time.Second},
		queue:      config.GetQueue(config.QueueImports),
		apiUrl:     srv.URL,
	}
	user := &models.User{ID: "test-user"}

	_, err := importer.Import(user, time.Now().AddDate(0, 0, -1), time.Now())
	assert.Error(t, err, "should return error when initial dump POST fails")
}

// Test: POST succeeds, checkDumpAvailable fails -> onDumpFailed closes channel
func TestDumpImport_CheckDumpFailed_ChannelCloses(t *testing.T) {
	initTestConfig(t)

	srv := mockWakatimeServer(t, map[string]http.HandlerFunc{
		config.WakatimeApiDataDumpUrl: func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusAccepted)
				writeJSON(w, map[string]interface{}{"data": map[string]interface{}{"id": "dump-1"}})
				return
			}
			// GET (checkDumpAvailable) -> fail
			w.WriteHeader(http.StatusInternalServerError)
		},
	})
	defer srv.Close()

	importer := &WakatimeDumpImporter{
		apiKey:     "test-key",
		httpClient: &http.Client{Timeout: 10 * time.Second},
		queue:      config.GetQueue(config.QueueImports),
		apiUrl:     srv.URL,
	}
	user := &models.User{ID: "test-user"}

	ch, err := importer.Import(user, time.Now().AddDate(0, 0, -1), time.Now())
	assert.NoError(t, err)

	// DispatchEvery fires after 10s, checkDumpAvailable will fail, onDumpFailed closes channel
	count, closed := drainWithTimeout(t, ch, testChannelTimeout)
	assert.True(t, closed, "channel should close when checkDumpAvailable fails")
	assert.Equal(t, 0, count)
}
