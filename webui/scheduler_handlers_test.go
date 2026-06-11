package webui_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mudler/LocalAGI/core/agent"
	"github.com/mudler/LocalAGI/core/scheduler"
	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/LocalAGI/core/types"
	"github.com/mudler/LocalAGI/webui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestSchedulerHandlers(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Scheduler Handlers Suite")
}

func noopActions(c *state.AgentConfig) func(ctx context.Context, pool *state.AgentPool) []types.Action {
	return func(ctx context.Context, pool *state.AgentPool) []types.Action { return nil }
}

func noopConnectors(c *state.AgentConfig) []state.Connector { return nil }

func noopPrompts(c *state.AgentConfig) func(ctx context.Context, pool *state.AgentPool) []agent.DynamicPrompt {
	return func(ctx context.Context, pool *state.AgentPool) []agent.DynamicPrompt { return nil }
}

func noopFilters(c *state.AgentConfig) types.JobFilters { return nil }

func createTestPool(tmpDir string) *state.AgentPool {
	pool, err := state.NewAgentPool(
		"", "", "", "", "", "http://localhost:0", "", tmpDir,
		noopActions, noopConnectors, noopPrompts, noopFilters,
		"", false, nil,
	)
	Expect(err).NotTo(HaveOccurred())
	return pool
}

func createTestApp(pool *state.AgentPool) *webui.App {
	return webui.NewApp(webui.WithPool(pool))
}

func doRequest(app *webui.App, method, path string, body interface{}) *http.Response {
	var bodyReader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, path, bodyReader)
	Expect(err).NotTo(HaveOccurred())
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req, -1)
	Expect(err).NotTo(HaveOccurred())
	return resp
}

func readJSON(resp *http.Response, v interface{}) {
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	Expect(json.Unmarshal(b, v)).To(Succeed())
}

var _ = Describe("Scheduler Task API", func() {
	var (
		tmpDir string
		pool   *state.AgentPool
		app    *webui.App
	)

	BeforeEach(func() {
		var err error
		tmpDir, err = os.MkdirTemp("", "sched-handler-test-*")
		Expect(err).NotTo(HaveOccurred())

		pool = createTestPool(tmpDir)
		app = createTestApp(pool)
	})

	AfterEach(func() {
		pool.StopAll()
		os.RemoveAll(tmpDir)
	})

	Context("when agent does not exist", func() {
		It("returns 404 for list tasks", func() {
			resp := doRequest(app, "GET", "/api/agent/nonexistent/tasks", nil)
			Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
		})

		It("returns 404 for create task", func() {
			resp := doRequest(app, "POST", "/api/agent/nonexistent/tasks", map[string]string{
				"prompt":         "test",
				"schedule_type":  "interval",
				"schedule_value": "60000",
			})
			Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
		})

		It("returns 404 for get task", func() {
			resp := doRequest(app, "GET", "/api/agent/nonexistent/tasks/some-id", nil)
			Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
		})

		It("returns 404 for delete task", func() {
			resp := doRequest(app, "DELETE", "/api/agent/nonexistent/tasks/some-id", nil)
			Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
		})

		It("returns 404 for pause task", func() {
			resp := doRequest(app, "PUT", "/api/agent/nonexistent/tasks/some-id/pause", nil)
			Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
		})

		It("returns 404 for resume task", func() {
			resp := doRequest(app, "PUT", "/api/agent/nonexistent/tasks/some-id/resume", nil)
			Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
		})

		It("returns 404 for get task runs", func() {
			resp := doRequest(app, "GET", "/api/agent/nonexistent/tasks/some-id/runs", nil)
			Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
		})
	})

	Context("with a running agent", func() {
		const agentName = "test-agent"

		BeforeEach(func() {
			err := pool.CreateAgent(agentName, &state.AgentConfig{Name: agentName})
			Expect(err).NotTo(HaveOccurred())
			// Verify agent is accessible
			Expect(pool.GetAgent(agentName)).NotTo(BeNil())
		})

		Context("task CRUD", func() {
			It("lists tasks returning empty array initially", func() {
				resp := doRequest(app, "GET", "/api/agent/"+agentName+"/tasks", nil)
				Expect(resp.StatusCode).To(Equal(http.StatusOK))

				var result map[string][]interface{}
				readJSON(resp, &result)
				Expect(result["tasks"]).To(BeEmpty())
			})

			It("creates a task and retrieves it", func() {
				body := map[string]string{
					"prompt":         "health check",
					"schedule_type":  "interval",
					"schedule_value": "60000",
				}
				resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", body)
				Expect(resp.StatusCode).To(Equal(http.StatusCreated))

				var task map[string]interface{}
				readJSON(resp, &task)
				Expect(task["id"]).NotTo(BeEmpty())
				Expect(task["agent_name"]).To(Equal(agentName))
				Expect(task["prompt"]).To(Equal("health check"))
				Expect(task["status"]).To(Equal("active"))

				// Get by ID
				taskID := task["id"].(string)
				resp2 := doRequest(app, "GET", "/api/agent/"+agentName+"/tasks/"+taskID, nil)
				Expect(resp2.StatusCode).To(Equal(http.StatusOK))

				var fetched map[string]interface{}
				readJSON(resp2, &fetched)
				Expect(fetched["id"]).To(Equal(taskID))
			})

			It("deletes a task", func() {
				body := map[string]string{
					"prompt":         "to delete",
					"schedule_type":  "interval",
					"schedule_value": "60000",
				}
				resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", body)
				Expect(resp.StatusCode).To(Equal(http.StatusCreated))

				var task map[string]interface{}
				readJSON(resp, &task)
				taskID := task["id"].(string)

				delResp := doRequest(app, "DELETE", "/api/agent/"+agentName+"/tasks/"+taskID, nil)
				Expect(delResp.StatusCode).To(Equal(http.StatusOK))

				// Verify deleted
				getResp := doRequest(app, "GET", "/api/agent/"+agentName+"/tasks/"+taskID, nil)
				Expect(getResp.StatusCode).To(Equal(http.StatusNotFound))
			})

			It("pauses and resumes a task", func() {
				body := map[string]string{
					"prompt":         "periodic",
					"schedule_type":  "interval",
					"schedule_value": "60000",
				}
				resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", body)
				Expect(resp.StatusCode).To(Equal(http.StatusCreated))

				var task map[string]interface{}
				readJSON(resp, &task)
				taskID := task["id"].(string)

				// Pause
				pauseResp := doRequest(app, "PUT", "/api/agent/"+agentName+"/tasks/"+taskID+"/pause", nil)
				Expect(pauseResp.StatusCode).To(Equal(http.StatusOK))

				getResp := doRequest(app, "GET", "/api/agent/"+agentName+"/tasks/"+taskID, nil)
				var paused map[string]interface{}
				readJSON(getResp, &paused)
				Expect(paused["status"]).To(Equal("paused"))

				// Resume
				resumeResp := doRequest(app, "PUT", "/api/agent/"+agentName+"/tasks/"+taskID+"/resume", nil)
				Expect(resumeResp.StatusCode).To(Equal(http.StatusOK))

				getResp2 := doRequest(app, "GET", "/api/agent/"+agentName+"/tasks/"+taskID, nil)
				var resumed map[string]interface{}
				readJSON(getResp2, &resumed)
				Expect(resumed["status"]).To(Equal("active"))
			})

			It("returns empty runs array for a new task", func() {
				body := map[string]string{
					"prompt":         "runs test",
					"schedule_type":  "interval",
					"schedule_value": "60000",
				}
				resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", body)
				var task map[string]interface{}
				readJSON(resp, &task)

				runsResp := doRequest(app, "GET", "/api/agent/"+agentName+"/tasks/"+task["id"].(string)+"/runs", nil)
				Expect(runsResp.StatusCode).To(Equal(http.StatusOK))

				var result map[string][]interface{}
				readJSON(runsResp, &result)
				Expect(result["runs"]).To(BeEmpty())
			})
		})

		Context("task ownership", func() {
			It("creates tasks scoped to the agent name from URL", func() {
				body := map[string]string{
					"prompt":         "owned task",
					"schedule_type":  "interval",
					"schedule_value": "60000",
				}
				resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", body)
				Expect(resp.StatusCode).To(Equal(http.StatusCreated))

				var task map[string]interface{}
				readJSON(resp, &task)
				Expect(task["agent_name"]).To(Equal(agentName))
			})

			It("isolates tasks between agents", func() {
				agent2 := "agent-two"
				err := pool.CreateAgent(agent2, &state.AgentConfig{Name: agent2})
				Expect(err).NotTo(HaveOccurred())

				// Create task on agent 1
				doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", map[string]string{
					"prompt": "agent1 task", "schedule_type": "interval", "schedule_value": "60000",
				})

				// Create task on agent 2
				doRequest(app, "POST", "/api/agent/"+agent2+"/tasks", map[string]string{
					"prompt": "agent2 task", "schedule_type": "interval", "schedule_value": "60000",
				})

				// List agent 1 tasks
				resp1 := doRequest(app, "GET", "/api/agent/"+agentName+"/tasks", nil)
				var r1 map[string][]map[string]interface{}
				readJSON(resp1, &r1)
				Expect(r1["tasks"]).To(HaveLen(1))
				Expect(r1["tasks"][0]["prompt"]).To(Equal("agent1 task"))

				// List agent 2 tasks
				resp2 := doRequest(app, "GET", "/api/agent/"+agent2+"/tasks", nil)
				var r2 map[string][]map[string]interface{}
				readJSON(resp2, &r2)
				Expect(r2["tasks"]).To(HaveLen(1))
				Expect(r2["tasks"][0]["prompt"]).To(Equal("agent2 task"))
			})
		})

		Context("invalid schedule rejection", func() {
			It("rejects missing prompt", func() {
				resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", map[string]string{
					"schedule_type": "cron", "schedule_value": "* * * * *",
				})
				Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
				var result map[string]string
				readJSON(resp, &result)
				Expect(result["error"]).To(ContainSubstring("prompt is required"))
			})

			It("rejects missing schedule_type", func() {
				resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", map[string]string{
					"prompt": "test", "schedule_value": "60000",
				})
				Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
			})

			It("rejects invalid schedule_type", func() {
				resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", map[string]string{
					"prompt": "test", "schedule_type": "bogus", "schedule_value": "60000",
				})
				Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
				var result map[string]string
				readJSON(resp, &result)
				Expect(result["error"]).To(ContainSubstring("invalid schedule_type"))
			})

			It("rejects invalid cron expression", func() {
				resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", map[string]string{
					"prompt": "test", "schedule_type": "cron", "schedule_value": "not a cron",
				})
				Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
			})

			It("rejects invalid interval value", func() {
				resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", map[string]string{
					"prompt": "test", "schedule_type": "interval", "schedule_value": "abc",
				})
				Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
			})

			It("rejects invalid once duration", func() {
				resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", map[string]string{
					"prompt": "test", "schedule_type": "once", "schedule_value": "not-a-duration",
				})
				Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))
			})
		})
	})
})

var _ = Describe("Scheduler Persistence and Limits", func() {
	Context("restart persistence", func() {
		It("retains tasks after store is closed and reopened", func() {
			tmpFile := filepath.Join(GinkgoT().TempDir(), "persist-test.json")

			store1, err := scheduler.NewJSONStore(tmpFile)
			Expect(err).NotTo(HaveOccurred())

			task, err := scheduler.NewTask("agent-a", "persist me", scheduler.ScheduleTypeInterval, "60000")
			Expect(err).NotTo(HaveOccurred())
			Expect(store1.Create(task)).To(Succeed())

			taskID := task.ID
			store1.Close()

			// Reopen store from the same file
			store2, err := scheduler.NewJSONStore(tmpFile)
			Expect(err).NotTo(HaveOccurred())
			defer store2.Close()

			reloaded, err := store2.Get(taskID)
			Expect(err).NotTo(HaveOccurred())
			Expect(reloaded.ID).To(Equal(taskID))
			Expect(reloaded.Prompt).To(Equal("persist me"))
			Expect(reloaded.AgentName).To(Equal("agent-a"))
			Expect(reloaded.Status).To(Equal(scheduler.TaskStatusActive))
		})

		It("retains task runs after store is closed and reopened", func() {
			tmpFile := filepath.Join(GinkgoT().TempDir(), "persist-runs-test.json")

			store1, err := scheduler.NewJSONStore(tmpFile)
			Expect(err).NotTo(HaveOccurred())

			task, _ := scheduler.NewTask("agent-a", "run test", scheduler.ScheduleTypeInterval, "60000")
			Expect(store1.Create(task)).To(Succeed())

			run := scheduler.NewTaskRun(task.ID)
			run.Status = "success"
			run.Result = "all good"
			run.DurationMs = 150
			Expect(store1.LogRun(run)).To(Succeed())
			store1.Close()

			store2, err := scheduler.NewJSONStore(tmpFile)
			Expect(err).NotTo(HaveOccurred())
			defer store2.Close()

			runs, err := store2.GetRuns(task.ID, 10)
			Expect(err).NotTo(HaveOccurred())
			Expect(runs).To(HaveLen(1))
			Expect(runs[0].Status).To(Equal("success"))
			Expect(runs[0].Result).To(Equal("all good"))
		})
	})

	Context("run history limit", func() {
		It("respects the limit parameter when retrieving runs", func() {
			tmpFile := filepath.Join(GinkgoT().TempDir(), "limit-test.json")

			store, err := scheduler.NewJSONStore(tmpFile)
			Expect(err).NotTo(HaveOccurred())
			defer store.Close()

			task, _ := scheduler.NewTask("agent-a", "limit test", scheduler.ScheduleTypeInterval, "60000")
			Expect(store.Create(task)).To(Succeed())

			// Log 5 runs
			for i := 0; i < 5; i++ {
				run := scheduler.NewTaskRun(task.ID)
				run.Status = "success"
				run.Result = fmt.Sprintf("run-%d", i)
				run.RunAt = time.Now().Add(time.Duration(i) * time.Second)
				Expect(store.LogRun(run)).To(Succeed())
			}

			// Limit to 2
			runs, err := store.GetRuns(task.ID, 2)
			Expect(err).NotTo(HaveOccurred())
			Expect(runs).To(HaveLen(2))

			// Large limit returns all
			allRuns, err := store.GetRuns(task.ID, 100)
			Expect(err).NotTo(HaveOccurred())
			Expect(allRuns).To(HaveLen(5))
		})

		It("handles limit query parameter via HTTP", func() {
			tmpDir := GinkgoT().TempDir()
			pool := createTestPool(tmpDir)
			defer pool.StopAll()
			app := createTestApp(pool)

			agentName := "limit-agent"
			err := pool.CreateAgent(agentName, &state.AgentConfig{Name: agentName})
			Expect(err).NotTo(HaveOccurred())

			// Create a task via API
			resp := doRequest(app, "POST", "/api/agent/"+agentName+"/tasks", map[string]string{
				"prompt": "limit http", "schedule_type": "interval", "schedule_value": "60000",
			})
			Expect(resp.StatusCode).To(Equal(http.StatusCreated))
			var task map[string]interface{}
			readJSON(resp, &task)
			taskID := task["id"].(string)

			// Verify limit param is accepted and returns valid response
			runsResp := doRequest(app, "GET", fmt.Sprintf("/api/agent/%s/tasks/%s/runs?limit=2", agentName, taskID), nil)
			Expect(runsResp.StatusCode).To(Equal(http.StatusOK))
			var result map[string][]interface{}
			readJSON(runsResp, &result)
			Expect(result["runs"]).To(BeEmpty())

			// Default limit (no param) also works
			runsResp2 := doRequest(app, "GET", fmt.Sprintf("/api/agent/%s/tasks/%s/runs", agentName, taskID), nil)
			Expect(runsResp2.StatusCode).To(Equal(http.StatusOK))
		})
	})
})
