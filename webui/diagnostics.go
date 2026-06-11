package webui

import (
	"encoding/json"
	"strings"

	fiber "github.com/gofiber/fiber/v2"
	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/LocalAGI/pkg/config"
	"github.com/mudler/LocalAGI/services"
)

// ActionDiagnosticsResponse is the top-level response for the diagnostics endpoint.
type ActionDiagnosticsResponse struct {
	Agent   string            `json:"agent"`
	Actions []ActionDiagnostic `json:"actions"`
}

// ActionDiagnostic describes the diagnostic status of a single action within an agent.
type ActionDiagnostic struct {
	Name         string            `json:"name"`
	Available    bool              `json:"available"`
	Reasons      []string          `json:"reasons,omitempty"`
	ConfigFields map[string]string `json:"configFields,omitempty"`
}

// sensitivePatterns lists substrings that identify sensitive configuration fields.
// Matching is case-insensitive.
var sensitivePatterns = []string{
	"token",
	"password",
	"secret",
	"apikey",
	"privatekey",
}

// isSensitiveField returns true if the field name matches any sensitive pattern.
func isSensitiveField(name string) bool {
	lower := strings.ToLower(name)
	for _, p := range sensitivePatterns {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

// redactConfig returns a copy of the config map with sensitive values replaced by "***".
func redactConfig(cfg map[string]string) map[string]string {
	out := make(map[string]string, len(cfg))
	for k, v := range cfg {
		if isSensitiveField(k) {
			out[k] = "***"
		} else {
			out[k] = v
		}
	}
	return out
}

// buildSchemaIndex creates a lookup map from action name to its config field schema.
func buildSchemaIndex(schemas []config.FieldGroup) map[string][]config.Field {
	idx := make(map[string][]config.Field, len(schemas))
	for _, fg := range schemas {
		idx[fg.Name] = fg.Fields
	}
	return idx
}

// diagnoseActions is a pure function that checks each action config against its schema.
// It does not instantiate or execute any action.
func diagnoseActions(actions []state.ActionsConfig, schemas []config.FieldGroup) []ActionDiagnostic {
	idx := buildSchemaIndex(schemas)
	results := make([]ActionDiagnostic, 0, len(actions))

	for _, ac := range actions {
		diag := ActionDiagnostic{
			Name:      ac.Name,
			Available: true,
		}

		// Unknown action check
		fields, known := idx[ac.Name]
		if !known {
			diag.Available = false
			diag.Reasons = append(diag.Reasons, "unknown action")
			results = append(results, diag)
			continue
		}

		// Parse JSON config
		cfg := make(map[string]string)
		if ac.Config != "" {
			if err := json.Unmarshal([]byte(ac.Config), &cfg); err != nil {
				diag.Available = false
				diag.Reasons = append(diag.Reasons, "bad JSON config: "+err.Error())
				results = append(results, diag)
				continue
			}
		}

		// Check required fields
		for _, f := range fields {
			if !f.Required {
				continue
			}
			val, exists := cfg[f.Name]
			if !exists || strings.TrimSpace(val) == "" {
				diag.Available = false
				diag.Reasons = append(diag.Reasons, "missing required field: "+f.Name)
			}
		}

		diag.ConfigFields = redactConfig(cfg)
		results = append(results, diag)
	}

	return results
}

// GetActionDiagnostics returns a Fiber handler for the diagnostics endpoint.
func (a *App) GetActionDiagnostics(pool *state.AgentPool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		cfg := pool.GetConfig(c.Params("name"))
		if cfg == nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Agent not found",
			})
		}

		schemas := services.DefaultActions
		result := diagnoseActions(cfg.Actions, schemas)

		return c.JSON(ActionDiagnosticsResponse{
			Agent:   cfg.Name,
			Actions: result,
		})
	}
}
