package webui

import (
	"strconv"

	"github.com/mudler/LocalAGI/core/scheduler"
	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/xlog"

	fiber "github.com/gofiber/fiber/v2"
)

const (
	defaultRunHistoryLimit = 50
	maxRunHistoryLimit     = 500
)

// createTaskRequest is the JSON body accepted by CreateTask.
type createTaskRequest struct {
	Prompt        string                 `json:"prompt"`
	ScheduleType  string                 `json:"schedule_type"`  // "cron", "interval", "once"
	ScheduleValue string                 `json:"schedule_value"` // cron expr, ms-interval string, or go duration
	Metadata      map[string]interface{} `json:"metadata,omitempty"`
}

// ListTasks returns all scheduled tasks owned by the agent identified by :name.
// GET /api/agent/:name/tasks
func (a *App) ListTasks(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		agentName := c.Params("name")
		agent := pool.GetAgent(agentName)
		if agent == nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "agent not found"})
		}

		sched := agent.Scheduler()
		if sched == nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "scheduler not available"})
		}

		tasks, err := sched.GetTasksByAgent(agentName)
		if err != nil {
			xlog.Error("Failed to list tasks", "agent", agentName, "error", err)
			return errorJSONMessage(c, err.Error())
		}

		// Guarantee a JSON array even when the agent has no tasks yet.
		if tasks == nil {
			tasks = []*scheduler.Task{}
		}

		return c.JSON(fiber.Map{"tasks": tasks})
	}
}

// CreateTask validates the schedule, binds the task to the agent in :name, and
// persists it through the agent's own scheduler store — no separate storage.
// POST /api/agent/:name/tasks
func (a *App) CreateTask(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		agentName := c.Params("name")
		agent := pool.GetAgent(agentName)
		if agent == nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "agent not found"})
		}

		sched := agent.Scheduler()
		if sched == nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "scheduler not available"})
		}

		var req createTaskRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body: " + err.Error()})
		}

		if req.Prompt == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "prompt is required"})
		}
		if req.ScheduleType == "" || req.ScheduleValue == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "schedule_type and schedule_value are required"})
		}

		// NewTask calls CalculateNextRun, which validates cron / interval / once values.
		task, err := scheduler.NewTask(agentName, req.Prompt, scheduler.ScheduleType(req.ScheduleType), req.ScheduleValue)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid schedule: " + err.Error()})
		}

		if req.Metadata != nil {
			task.Metadata = req.Metadata
		}

		if err := sched.CreateTask(task); err != nil {
			xlog.Error("Failed to create task", "agent", agentName, "error", err)
			return errorJSONMessage(c, err.Error())
		}

		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"task": task})
	}
}

// PauseTask sets a task's status to paused. Ownership is enforced: the task must
// belong to the agent in :name.
// PUT /api/agent/:name/tasks/:id/pause
func (a *App) PauseTask(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		agentName := c.Params("name")
		taskID := c.Params("id")

		agent := pool.GetAgent(agentName)
		if agent == nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "agent not found"})
		}

		sched := agent.Scheduler()
		if sched == nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "scheduler not available"})
		}

		if err := enforceTaskOwnership(sched, taskID, agentName); err != nil {
			return errToResponse(c, err)
		}

		if err := sched.PauseTask(taskID); err != nil {
			xlog.Error("Failed to pause task", "task_id", taskID, "error", err)
			return errorJSONMessage(c, err.Error())
		}

		return statusJSONMessage(c, "ok")
	}
}

// ResumeTask sets a paused task back to active and recalculates NextRun.
// PUT /api/agent/:name/tasks/:id/resume
func (a *App) ResumeTask(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		agentName := c.Params("name")
		taskID := c.Params("id")

		agent := pool.GetAgent(agentName)
		if agent == nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "agent not found"})
		}

		sched := agent.Scheduler()
		if sched == nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "scheduler not available"})
		}

		if err := enforceTaskOwnership(sched, taskID, agentName); err != nil {
			return errToResponse(c, err)
		}

		if err := sched.ResumeTask(taskID); err != nil {
			xlog.Error("Failed to resume task", "task_id", taskID, "error", err)
			return errorJSONMessage(c, err.Error())
		}

		return statusJSONMessage(c, "ok")
	}
}

// DeleteTask removes a task and its scheduled executions.
// DELETE /api/agent/:name/tasks/:id
func (a *App) DeleteTask(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		agentName := c.Params("name")
		taskID := c.Params("id")

		agent := pool.GetAgent(agentName)
		if agent == nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "agent not found"})
		}

		sched := agent.Scheduler()
		if sched == nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "scheduler not available"})
		}

		if err := enforceTaskOwnership(sched, taskID, agentName); err != nil {
			return errToResponse(c, err)
		}

		if err := sched.DeleteTask(taskID); err != nil {
			xlog.Error("Failed to delete task", "task_id", taskID, "error", err)
			return errorJSONMessage(c, err.Error())
		}

		return statusJSONMessage(c, "ok")
	}
}

// GetTaskRuns returns the execution history of a task, newest first.
// Honors an optional ?limit=N query parameter (default 50, max 500).
// GET /api/agent/:name/tasks/:id/runs
func (a *App) GetTaskRuns(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		agentName := c.Params("name")
		taskID := c.Params("id")

		agent := pool.GetAgent(agentName)
		if agent == nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "agent not found"})
		}

		sched := agent.Scheduler()
		if sched == nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "scheduler not available"})
		}

		if err := enforceTaskOwnership(sched, taskID, agentName); err != nil {
			return errToResponse(c, err)
		}

		limit := defaultRunHistoryLimit
		if q := c.Query("limit"); q != "" {
			parsed, err := strconv.Atoi(q)
			if err != nil || parsed < 1 {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid limit"})
			}
			limit = parsed
			if limit > maxRunHistoryLimit {
				limit = maxRunHistoryLimit
			}
		}

		runs, err := sched.GetTaskRuns(taskID, limit)
		if err != nil {
			xlog.Error("Failed to get task runs", "task_id", taskID, "error", err)
			return errorJSONMessage(c, err.Error())
		}

		if runs == nil {
			runs = []*scheduler.TaskRun{}
		}

		return c.JSON(fiber.Map{"runs": runs})
	}
}

// enforceTaskOwnership verifies the task exists and its AgentName matches the
// URL parameter, preventing cross-agent access.
func enforceTaskOwnership(sched *scheduler.Scheduler, taskID, agentName string) error {
	task, err := sched.GetTask(taskID)
	if err != nil {
		return &apiError{status: fiber.StatusNotFound, message: "task not found"}
	}
	if task.AgentName != agentName {
		return &apiError{status: fiber.StatusForbidden, message: "task does not belong to this agent"}
	}
	return nil
}

// apiError carries an HTTP status code alongside a human-readable message so
// errToResponse can map domain errors to the right response code.
type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string { return e.message }

func errToResponse(c *fiber.Ctx, err error) error {
	if ae, ok := err.(*apiError); ok {
		return c.Status(ae.status).JSON(fiber.Map{"error": ae.message})
	}
	return errorJSONMessage(c, err.Error())
}
