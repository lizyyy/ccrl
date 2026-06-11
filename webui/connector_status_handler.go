package webui

import (
	fiber "github.com/gofiber/fiber/v2"

	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/LocalAGI/services"
)

// GetConnectorStatus returns the configuration health of each connector
// attached to an agent. Sensitive values (tokens, passwords) are redacted.
// No outbound connections are made to external services.
func (a *App) GetConnectorStatus(pool *state.AgentPool) func(c *fiber.Ctx) error {
	return func(c *fiber.Ctx) error {
		name := c.Params("name")
		config := pool.GetConfig(name)
		if config == nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Agent not found",
			})
		}

		result := services.GetAgentConnectorsStatus(name, config)
		return c.JSON(result)
	}
}
