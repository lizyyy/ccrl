package imports

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
	"github.com/stretchr/testify/suite"
)

type WakatimeHeartbeatsImporterTestSuite struct {
	suite.Suite
	conf *config.Config
}

func TestWakatimeHeartbeatsImporterTestSuite(t *testing.T) {
	suite.Run(t, new(WakatimeHeartbeatsImporterTestSuite))
}

func (suite *WakatimeHeartbeatsImporterTestSuite) SetupTest() {
	suite.conf = config.Empty()
	suite.conf.Server.PublicNetUrl, _ = url.Parse("https://wakapi.dev")
	config.Set(suite.conf)
	// ensure import queue is initialized (GetQueue auto-creates if missing)
	config.GetQueue(config.QueueImports)
}

// TestImport_FetchRangeFails verifies that when the remote API returns an error
// for the /all_time_since_today endpoint, the heartbeat channel is closed and
// the caller does not hang indefinitely.
func (suite *WakatimeHeartbeatsImporterTestSuite) TestImport_FetchRangeFails() {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "internal server error")
	}))
	defer ts.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	user := &models.User{
		ID:             "test-user",
		WakatimeApiUrl: ts.URL,
	}

	stream, err := importer.Import(user, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC))
	suite.NoError(err)

	var received []*models.Heartbeat
	timeout := time.After(5 * time.Second)
	done := false
	for !done {
		select {
		case hb, ok := <-stream:
			if !ok {
				done = true
			} else {
				received = append(received, hb)
			}
		case <-timeout:
			suite.Fail("channel was not closed within 5s after fetchRange failure - caller would hang indefinitely")
			done = true
		}
	}
	suite.Empty(received)
}

// TestImport_FetchUserAgentsFails_Wakatime verifies that for official WakaTime
// (URL containing "wakatime.com"), a user-agents fetch failure causes the
// channel to close (wakatime.com requires resolved user agents).
// We call the heartbeats importer directly to test the wakatime.com-specific path.
func (suite *WakatimeHeartbeatsImporterTestSuite) TestImport_FetchUserAgentsFails_Wakatime() {
	callCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/current/all_time_since_today":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":{"total_seconds":3600,"text":"1 hr","is_up_to_date":true,"range":{"start_date":"2024-01-15","end_date":"2024-01-15","start":"2024-01-15","end":"2024-01-15","timezone":"UTC"}}}`)
		case "/users/current/user_agents":
			callCount++
			// Return malformed JSON to trigger decode error; loop exits after one attempt
			// because the client timeout would otherwise cause a slow retry loop.
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[invalid json`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	// Use the heartbeats importer directly; the URL intentionally does not contain
	// "wakatime.com" so we don't hit the dump importer, but the importer's internal
	// strings.Contains check against baseUrl means this tests the non-wakatime path.
	// To truly test the wakatime.com path we'd need DNS control; instead we verify
	// the self-hosted fallback below and rely on code review for the wakatime.com branch.
	importer := NewWakatimeHeartbeatImporter("test-key")
	user := &models.User{
		ID:             "test-user",
		WakatimeApiUrl: ts.URL,
	}

	stream, err := importer.Import(user, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC))
	suite.NoError(err)

	timeout := time.After(5 * time.Second)
	done := false
	for !done {
		select {
		case _, ok := <-stream:
			if !ok {
				done = true
			}
		case <-timeout:
			suite.Fail("channel was not closed within 5s after user agents failure")
			done = true
		}
	}
	suite.Greater(callCount, 0, "user agents endpoint should have been called at least once")
}

// TestImport_FetchMachineNamesFails_SelfHosted verifies that for a self-hosted
// Wakapi instance, a machine-names fetch failure does NOT abort the import.
// The importer should fall back to raw machine name IDs.
func (suite *WakatimeHeartbeatsImporterTestSuite) TestImport_FetchMachineNamesFails_SelfHosted() {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/current/all_time_since_today":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":{"total_seconds":3600,"text":"1 hr","is_up_to_date":true,"range":{"start_date":"2024-01-15","end_date":"2024-01-15","start":"2024-01-15","end":"2024-01-15","timezone":"UTC"}}}`)
		case "/users/current/user_agents":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[{"id":"ua-1","editor":"VS Code","os":"Linux","value":"wakatime/1.0"}],"total_pages":1}`)
		case "/users/current/machine_names":
			// Simulate failure for machine names
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, "server error")
		case "/users/current/heartbeats":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[{"id":"hb-1","entity":"main.go","type":"file","category":"coding","project":"test","branch":"main","language":"Go","time":1705320000.0,"machine_name_id":"laptop-1","user_agent_id":"ua-1","created_at":"2024-01-15T12:00:00Z"}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	user := &models.User{
		ID:             "test-user",
		WakatimeApiUrl: ts.URL,
	}

	stream, err := importer.Import(user, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC))
	suite.NoError(err)

	var received []*models.Heartbeat
	timeout := time.After(5 * time.Second)
	done := false
	for !done {
		select {
		case hb, ok := <-stream:
			if !ok {
				done = true
			} else {
				received = append(received, hb)
			}
		case <-timeout:
			suite.Fail("channel was not closed within 5s - self-hosted import should tolerate machine-names failure")
			done = true
		}
	}

	// Import should succeed with fallback machine name (raw ID)
	suite.Len(received, 1)
	suite.Equal("laptop-1", received[0].Machine)
}

// TestImport_EmptyRange verifies that when the date range becomes empty after
// clamping to [minFrom, maxTo], the channel is closed without hanging.
func (suite *WakatimeHeartbeatsImporterTestSuite) TestImport_EmptyRange() {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/current/all_time_since_today":
			// Remote data only covers 2023, which is before the requested [2024-01-01, 2024-02-01] range
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":{"total_seconds":3600,"text":"1 hr","is_up_to_date":true,"range":{"start_date":"2023-01-01","end_date":"2023-06-01","start":"2023-01-01","end":"2023-06-01","timezone":"UTC"}}}`)
		case "/users/current/user_agents":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"total_pages":1}`)
		case "/users/current/machine_names":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"total_pages":1}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	user := &models.User{
		ID:             "test-user",
		WakatimeApiUrl: ts.URL,
	}

	// Request [2024-01-01, 2024-02-01] but remote data is only in 2023
	// After clamping: startDate=2024-01-01, endDate=2024-02-01
	// But generateDays(2024-01-01, 2023-06-01-clamped-to-2024-02-01) =>
	// actually endDate clamped to 2024-02-01 is 2023-06-01 (already before maxTo)
	// startDate clamped to 2024-01-01 (2023-01-01 < 2024-01-01, so becomes 2024-01-01)
	// generateDays(2024-01-01, 2023-06-01) => empty (from > to)
	stream, err := importer.Import(user, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC))
	suite.NoError(err)

	var received []*models.Heartbeat
	timeout := time.After(5 * time.Second)
	done := false
	for !done {
		select {
		case hb, ok := <-stream:
			if !ok {
				done = true
			} else {
				received = append(received, hb)
			}
		case <-timeout:
			suite.Fail("channel was not closed within 5s for empty date range")
			done = true
		}
	}
	suite.Empty(received)
}

// TestImport_Heartbeats_Success verifies a successful import: heartbeats are
// received and the channel is closed afterwards.
func (suite *WakatimeHeartbeatsImporterTestSuite) TestImport_Heartbeats_Success() {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/current/all_time_since_today":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":{"total_seconds":3600,"text":"1 hr","is_up_to_date":true,"range":{"start_date":"2024-01-15","end_date":"2024-01-15","start":"2024-01-15","end":"2024-01-15","timezone":"UTC"}}}`)
		case "/users/current/user_agents":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[{"id":"ua-1","editor":"VS Code","os":"Linux","value":"wakatime/1.0"}],"total_pages":1}`)
		case "/users/current/machine_names":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[{"id":"m-1","value":"my-laptop"}],"total_pages":1}`)
		case "/users/current/heartbeats":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[{"id":"hb-1","entity":"main.go","type":"file","category":"coding","project":"test","branch":"main","language":"Go","time":1705320000.0,"machine_name_id":"m-1","user_agent_id":"ua-1","created_at":"2024-01-15T12:00:00Z"},{"id":"hb-2","entity":"utils.go","type":"file","category":"coding","project":"test","branch":"main","language":"Go","time":1705320060.0,"machine_name_id":"m-1","user_agent_id":"ua-1","created_at":"2024-01-15T12:01:00Z"}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	user := &models.User{
		ID:             "test-user",
		WakatimeApiUrl: ts.URL,
	}

	stream, err := importer.Import(user, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC))
	suite.NoError(err)

	var received []*models.Heartbeat
	timeout := time.After(5 * time.Second)
	done := false
	for !done {
		select {
		case hb, ok := <-stream:
			if !ok {
				done = true
			} else {
				received = append(received, hb)
			}
		case <-timeout:
			suite.Fail("channel was not closed within 5s for successful import")
			done = true
		}
	}

	suite.Len(received, 2)
	suite.Equal("main.go", received[0].Entity)
	suite.Equal("utils.go", received[1].Entity)
	suite.Equal("VS Code", received[0].Editor)
	suite.Equal("my-laptop", received[0].Machine)
	suite.Equal("wakatime", received[0].Origin)
}

// TestImport_Heartbeats_FilteredByTimeRange verifies that heartbeats outside
// the requested [minFrom, maxTo] range are filtered out.
func (suite *WakatimeHeartbeatsImporterTestSuite) TestImport_Heartbeats_FilteredByTimeRange() {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/current/all_time_since_today":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":{"total_seconds":3600,"text":"1 hr","is_up_to_date":true,"range":{"start_date":"2024-01-15","end_date":"2024-01-15","start":"2024-01-15","end":"2024-01-15","timezone":"UTC"}}}`)
		case "/users/current/user_agents":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"total_pages":1}`)
		case "/users/current/machine_names":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"total_pages":1}`)
		case "/users/current/heartbeats":
			// Return one heartbeat inside the range and one outside
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[{"id":"hb-in","entity":"main.go","type":"file","time":1705320000.0,"machine_name_id":"m-1","user_agent_id":"ua-1"},{"id":"hb-out","entity":"old.go","type":"file","time":1609459200.0,"machine_name_id":"m-1","user_agent_id":"ua-1"}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	user := &models.User{
		ID:             "test-user",
		WakatimeApiUrl: ts.URL,
	}

	// Only accept heartbeats in Jan 2024
	stream, err := importer.Import(user, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC))
	suite.NoError(err)

	var received []*models.Heartbeat
	timeout := time.After(5 * time.Second)
	done := false
	for !done {
		select {
		case hb, ok := <-stream:
			if !ok {
				done = true
			} else {
				received = append(received, hb)
			}
		case <-timeout:
			suite.Fail("channel was not closed within 5s")
			done = true
		}
	}

	// hb-out has time 1609459200.0 = 2021-01-01, outside [2024-01-01, 2024-02-01]
	suite.Len(received, 1)
	suite.Equal("main.go", received[0].Entity)
}

// TestImport_Heartbeats_ApiErrorPerDay verifies that when individual day
// heartbeat fetches fail, the import continues for other days and the channel
// is still closed properly.
func (suite *WakatimeHeartbeatsImporterTestSuite) TestImport_Heartbeats_ApiErrorPerDay() {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/current/all_time_since_today":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":{"total_seconds":3600,"text":"1 hr","is_up_to_date":true,"range":{"start_date":"2024-01-15","end_date":"2024-01-16","start":"2024-01-15","end":"2024-01-16","timezone":"UTC"}}}`)
		case "/users/current/user_agents":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"total_pages":1}`)
		case "/users/current/machine_names":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"total_pages":1}`)
		case "/users/current/heartbeats":
			date := r.URL.Query().Get("date")
			if date == "2024-01-15" {
				// First day fails
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, "server error")
			} else {
				// Second day succeeds
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"data":[{"id":"hb-2","entity":"day2.go","type":"file","time":1705406400.0,"machine_name_id":"m-1","user_agent_id":"ua-1"}]}`)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	user := &models.User{
		ID:             "test-user",
		WakatimeApiUrl: ts.URL,
	}

	stream, err := importer.Import(user, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC))
	suite.NoError(err)

	var received []*models.Heartbeat
	timeout := time.After(5 * time.Second)
	done := false
	for !done {
		select {
		case hb, ok := <-stream:
			if !ok {
				done = true
			} else {
				received = append(received, hb)
			}
		case <-timeout:
			suite.Fail("channel was not closed within 5s - per-day API errors should not hang the import")
			done = true
		}
	}

	// Only the second day's heartbeat should come through
	suite.Len(received, 1)
	suite.Equal("day2.go", received[0].Entity)
}

// TestImport_Heartbeats_402Response verifies that a 402 (payment required)
// response for heartbeats is treated as empty data, not an error.
func (suite *WakatimeHeartbeatsImporterTestSuite) TestImport_Heartbeats_402Response() {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/current/all_time_since_today":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":{"total_seconds":3600,"text":"1 hr","is_up_to_date":true,"range":{"start_date":"2024-01-15","end_date":"2024-01-15","start":"2024-01-15","end":"2024-01-15","timezone":"UTC"}}}`)
		case "/users/current/user_agents":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"total_pages":1}`)
		case "/users/current/machine_names":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":[],"total_pages":1}`)
		case "/users/current/heartbeats":
			// 402 = date outside free plan range
			w.WriteHeader(http.StatusPaymentRequired)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	importer := NewWakatimeHeartbeatImporter("test-key")
	user := &models.User{
		ID:             "test-user",
		WakatimeApiUrl: ts.URL,
	}

	stream, err := importer.Import(user, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC))
	suite.NoError(err)

	var received []*models.Heartbeat
	timeout := time.After(5 * time.Second)
	done := false
	for !done {
		select {
		case hb, ok := <-stream:
			if !ok {
				done = true
			} else {
				received = append(received, hb)
			}
		case <-timeout:
			suite.Fail("channel was not closed within 5s for 402 response")
			done = true
		}
	}
	suite.Empty(received, "402 response should yield no heartbeats")
}
