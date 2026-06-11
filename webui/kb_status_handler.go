package webui

import (
	fiber "github.com/gofiber/fiber/v2"
	"github.com/mudler/LocalAGI/core/state"
)

// KBStatus returns the effective knowledge base status for an agent.
// It reads from the persisted config without restarting the agent.
func (a *App) KBStatus(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		name := c.Params("name")
		config := pool.GetConfig(name)
		if config == nil {
			return errorJSONMessage(c, "Agent not found")
		}

		status := state.ComputeKBStatus(config, pool.HasRAGProvider(), a.config.LocalRAGURL)
		return c.JSON(status)
	}
}
