package webui

import (
	"fmt"
	"strconv"

	fiber "github.com/gofiber/fiber/v2"
	"github.com/mudler/LocalAGI/core/scheduler"
	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/LocalAGI/core/types"
)

func getAgentScheduler(pool *state.AgentPool, name string) (types.TaskScheduler, error) {
	agent := pool.GetAgent(name)
	if agent == nil {
		return nil, fmt.Errorf("agent not found")
	}
	sched := agent.SharedState().Scheduler
	if sched == nil {
		return nil, fmt.Errorf("scheduler not initialized for agent")
	}
	return sched, nil
}

type createTaskRequest struct {
	Prompt        string `json:"prompt"`
	ScheduleType  string `json:"schedule_type"`
	ScheduleValue string `json:"schedule_value"`
}

func (a *App) ListTasks(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		sched, err := getAgentScheduler(pool, c.Params("name"))
		if err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		}

		tasks, err := sched.GetAllTasks()
		if err != nil {
			return errorJSONMessage(c, err.Error())
		}

		if tasks == nil {
			tasks = []*scheduler.Task{}
		}

		return c.JSON(fiber.Map{"tasks": tasks})
	}
}

func (a *App) CreateScheduledTask(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		agentName := c.Params("name")

		sched, err := getAgentScheduler(pool, agentName)
		if err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		}

		var req createTaskRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
		}

		if req.Prompt == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "prompt is required"})
		}
		if req.ScheduleType == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "schedule_type is required"})
		}
		if req.ScheduleValue == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "schedule_value is required"})
		}

		schedType := scheduler.ScheduleType(req.ScheduleType)
		switch schedType {
		case scheduler.ScheduleTypeCron, scheduler.ScheduleTypeInterval, scheduler.ScheduleTypeOnce:
		default:
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": fmt.Sprintf("invalid schedule_type: %q, must be one of: cron, interval, once", req.ScheduleType),
			})
		}

		task, err := scheduler.NewTask(agentName, req.Prompt, schedType, req.ScheduleValue)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}

		if err := sched.CreateTask(task); err != nil {
			return errorJSONMessage(c, err.Error())
		}

		return c.Status(fiber.StatusCreated).JSON(task)
	}
}

func (a *App) GetScheduledTask(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		sched, err := getAgentScheduler(pool, c.Params("name"))
		if err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		}

		task, err := sched.GetTask(c.Params("taskId"))
		if err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		}

		return c.JSON(task)
	}
}

func (a *App) DeleteScheduledTask(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		sched, err := getAgentScheduler(pool, c.Params("name"))
		if err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		}

		if err := sched.DeleteTask(c.Params("taskId")); err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		}

		return statusJSONMessage(c, "ok")
	}
}

func (a *App) PauseScheduledTask(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		sched, err := getAgentScheduler(pool, c.Params("name"))
		if err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		}

		if err := sched.PauseTask(c.Params("taskId")); err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		}

		return statusJSONMessage(c, "ok")
	}
}

func (a *App) ResumeScheduledTask(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		sched, err := getAgentScheduler(pool, c.Params("name"))
		if err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		}

		if err := sched.ResumeTask(c.Params("taskId")); err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		}

		return statusJSONMessage(c, "ok")
	}
}

func (a *App) GetScheduledTaskRuns(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		sched, err := getAgentScheduler(pool, c.Params("name"))
		if err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		}

		limit := 50
		if q := c.Query("limit"); q != "" {
			if v, err := strconv.Atoi(q); err == nil && v > 0 {
				limit = v
			}
		}

		runs, err := sched.GetTaskRuns(c.Params("taskId"), limit)
		if err != nil {
			return errorJSONMessage(c, err.Error())
		}

		if runs == nil {
			runs = []*scheduler.TaskRun{}
		}

		return c.JSON(fiber.Map{"runs": runs})
	}
}
