package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mudler/LocalAGI/core/action"
	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/LocalAGI/core/types"
)

// ValidationError collects all validation failures for a custom actions directory.
type ValidationError struct {
	Errors []string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation failed: %s", strings.Join(e.Errors, "; "))
}

// ValidateCustomActions validates all .go files in the given directory without
// executing any Run() logic. It checks that:
//   - The directory exists and is readable
//   - Each .go file parses without syntax errors (Yaegi)
//   - Definition() and RequiredFields() functions exist with correct signatures
//   - No duplicate action names across files
//
// On success it returns the parsed actions and a nil error.
// On failure it returns nil actions and a *ValidationError listing all issues.
func ValidateCustomActions(
	customActionsDir string,
	existingActionConfigs map[string]map[string]string,
) ([]types.Action, error) {
	if _, err := os.Stat(customActionsDir); err != nil {
		return nil, fmt.Errorf("custom actions directory not found: %s", customActionsDir)
	}

	files, err := os.ReadDir(customActionsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read custom actions directory: %w", err)
	}

	var validationErr ValidationError
	var validActions []types.Action
	// Track action names to source file for duplicate detection.
	seen := map[string]string{}

	for _, file := range files {
		if filepath.Ext(file.Name()) != ".go" {
			continue
		}

		content, err := os.ReadFile(filepath.Join(customActionsDir, file.Name()))
		if err != nil {
			validationErr.Errors = append(validationErr.Errors,
				fmt.Sprintf("%s: failed to read file: %v", file.Name(), err))
			continue
		}

		actionName := strings.TrimSuffix(file.Name(), ".go")

		actionConfig := map[string]string{
			"name":        actionName,
			"description": "",
			"code":        string(content),
			"unsafe":      "false",
		}

		if c, exists := existingActionConfigs[actionName]; exists {
			actionConfig[descriptionField] = c[descriptionField]
			actionConfig[nameField] = c[nameField]
			actionConfig[configurationField] = c[configurationField]
		}

		customAction, err := action.NewCustom(actionConfig, "")
		if err != nil {
			validationErr.Errors = append(validationErr.Errors,
				fmt.Sprintf("%s: syntax error: %v", file.Name(), err))
			continue
		}

		if err := customAction.ValidateDefinition(); err != nil {
			validationErr.Errors = append(validationErr.Errors,
				fmt.Sprintf("%s: %v", file.Name(), err))
			continue
		}

		// Duplicate action name check.
		defName := customAction.Definition().Name.String()
		if prev, dup := seen[defName]; dup {
			validationErr.Errors = append(validationErr.Errors,
				fmt.Sprintf("%s: duplicate action name %q (already defined in %s)", file.Name(), defName, prev))
			continue
		}
		seen[defName] = file.Name()

		validActions = append(validActions, customAction)
	}

	if len(validationErr.Errors) > 0 {
		return nil, &validationErr
	}
	return validActions, nil
}

// ReloadCustomActionsForAgent validates custom actions in the configured directory,
// then atomically replaces the custom-directory actions on the named agent.
// Service actions (non-CustomAction types) are preserved.
// On validation failure the agent's existing actions are not modified.
func ReloadCustomActionsForAgent(pool *state.AgentPool, agentName, customActionsDir string) error {
	ag := pool.GetAgent(agentName)
	if ag == nil {
		return fmt.Errorf("agent %q not found", agentName)
	}

	config := pool.GetConfig(agentName)

	// Build existingActionConfigs from the agent's persistent config,
	// mirroring the logic in Actions() (services/actions.go).
	existingActionConfigs := map[string]map[string]string{}
	if config != nil {
		for _, ac := range config.Actions {
			var c map[string]string
			if err := json.Unmarshal([]byte(ac.Config), &c); err == nil {
				existingActionConfigs[ac.Name] = c
			}
		}
	}

	newCustomActions, err := ValidateCustomActions(customActionsDir, existingActionConfigs)
	if err != nil {
		return err
	}

	// Partition current actions: keep non-custom (service) actions, drop old custom actions.
	currentActions := ag.GetActions()
	var kept types.Actions
	for _, act := range currentActions {
		if _, isCustom := act.(*action.CustomAction); !isCustom {
			kept = append(kept, act)
		}
	}

	ag.SetActions(append(kept, newCustomActions...))
	return nil
}
