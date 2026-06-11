package services

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mudler/LocalAGI/core/state"
)

// ConnectorStatus describes the health of a single connector entry.
type ConnectorStatus struct {
	Type          string            `json:"type"`
	Configured    bool              `json:"configured"`
	Status        string            `json:"status"` // "ok", "misconfigured", "unknown_type", "invalid_config"
	MissingFields []string          `json:"missing_fields,omitempty"`
	Reason        string            `json:"reason,omitempty"`
	LastError     string            `json:"last_error,omitempty"`
	Config        map[string]string `json:"config,omitempty"`
}

// AgentConnectorsStatus is the top-level response for the connector status endpoint.
type AgentConnectorsStatus struct {
	Agent      string            `json:"agent"`
	Connectors []ConnectorStatus `json:"connectors"`
}

// connectorRequiredFields maps each known connector type to its required config keys.
var connectorRequiredFields = map[string][]string{
	ConnectorSlack:        {"appToken", "botToken"},
	ConnectorTelegram:     {"token"},
	ConnectorDiscord:      {"token"},
	ConnectorIRC:          {"server", "port", "nickname", "channel"},
	ConnectorMatrix:       {"homeserverURL", "userID", "accessToken"},
	ConnectorEmail:        {"smtpServer", "imapServer", "username", "name", "password", "email"},
	ConnectorGithubIssues: {"token", "repository", "owner"},
	ConnectorGithubPRs:    {"token", "repository", "owner"},
	ConnectorTwitter:      {"token", "botUsername"},
}

// connectorSensitiveFields maps each known connector type to fields that must be redacted.
var connectorSensitiveFields = map[string][]string{
	ConnectorSlack:        {"appToken", "botToken"},
	ConnectorTelegram:     {"token"},
	ConnectorDiscord:      {"token"},
	ConnectorIRC:          {},
	ConnectorMatrix:       {"accessToken"},
	ConnectorEmail:        {"password"},
	ConnectorGithubIssues: {"token"},
	ConnectorGithubPRs:    {"token"},
	ConnectorTwitter:      {"token"},
}

// RedactValue masks a sensitive string. Values shorter than 8 characters are
// fully replaced; longer values show the first 4 characters followed by "***".
func RedactValue(v string) string {
	if len(v) < 8 {
		return "***"
	}
	return v[:4] + "***"
}

// ValidateConnectorConfig checks a single ConnectorConfig entry and returns its status.
func ValidateConnectorConfig(cc state.ConnectorConfig) ConnectorStatus {
	cs := ConnectorStatus{
		Type: cc.Type,
	}

	// Unknown connector type
	required, known := connectorRequiredFields[cc.Type]
	if !known {
		cs.Status = "unknown_type"
		cs.Reason = fmt.Sprintf("unknown connector type: %s", cc.Type)
		return cs
	}

	// Parse config JSON
	var config map[string]string
	if err := json.Unmarshal([]byte(cc.Config), &config); err != nil {
		cs.Status = "invalid_config"
		cs.Reason = fmt.Sprintf("failed to parse connector config: %s", err.Error())
		return cs
	}

	// Check required fields
	var missing []string
	for _, field := range required {
		val, exists := config[field]
		if !exists || strings.TrimSpace(val) == "" {
			missing = append(missing, field)
		}
	}

	// Build redacted config copy
	sensitive := connectorSensitiveFields[cc.Type]
	sensitiveSet := make(map[string]bool, len(sensitive))
	for _, f := range sensitive {
		sensitiveSet[f] = true
	}

	redacted := make(map[string]string, len(config))
	for k, v := range config {
		if sensitiveSet[k] && v != "" {
			redacted[k] = RedactValue(v)
		} else {
			redacted[k] = v
		}
	}
	cs.Config = redacted
	cs.Configured = true

	if len(missing) > 0 {
		cs.Status = "misconfigured"
		cs.MissingFields = missing
		cs.Reason = fmt.Sprintf("missing required fields: %s", strings.Join(missing, ", "))
	} else {
		cs.Status = "ok"
	}

	return cs
}

// GetAgentConnectorsStatus builds connector statuses for all connectors of an agent.
func GetAgentConnectorsStatus(agentName string, agentConfig *state.AgentConfig) AgentConnectorsStatus {
	result := AgentConnectorsStatus{
		Agent:      agentName,
		Connectors: make([]ConnectorStatus, 0, len(agentConfig.Connector)),
	}

	for _, cc := range agentConfig.Connector {
		cs := ValidateConnectorConfig(cc)
		result.Connectors = append(result.Connectors, cs)
	}

	return result
}
