package services

import (
	"encoding/json"
	"fmt"

	"github.com/mudler/LocalAGI/pkg/config"
	"github.com/mudler/LocalAGI/services/connectors"
	"github.com/mudler/xlog"

	"github.com/mudler/LocalAGI/core/state"
)

const (
	// Connectors
	ConnectorIRC          = "irc"
	ConnectorTelegram     = "telegram"
	ConnectorSlack        = "slack"
	ConnectorDiscord      = "discord"
	ConnectorGithubIssues = "github-issues"
	ConnectorGithubPRs    = "github-prs"
	ConnectorTwitter      = "twitter"
	ConnectorMatrix       = "matrix"
	ConnectorEmail        = "email"
)

var AvailableConnectors = []string{
	ConnectorIRC,
	ConnectorTelegram,
	ConnectorSlack,
	ConnectorDiscord,
	ConnectorGithubIssues,
	ConnectorGithubPRs,
	ConnectorTwitter,
	ConnectorMatrix,
	ConnectorEmail,
}

func Connectors(a *state.AgentConfig) []state.Connector {
	conns := []state.Connector{}

	for _, c := range a.Connector {
		var config map[string]string
		if err := json.Unmarshal([]byte(c.Config), &config); err != nil {
			xlog.Info("Error unmarshalling connector config", err)
			continue
		}
		switch c.Type {
		case ConnectorTelegram:
			cc, err := connectors.NewTelegramConnector(config)
			if err != nil {
				xlog.Info("Error creating telegram connector", err)
				continue
			}

			conns = append(conns, cc)
		case ConnectorSlack:
			conns = append(conns, connectors.NewSlack(config))
		case ConnectorDiscord:
			conns = append(conns, connectors.NewDiscord(config))
		case ConnectorGithubIssues:
			conns = append(conns, connectors.NewGithubIssueWatcher(config))
		case ConnectorGithubPRs:
			conns = append(conns, connectors.NewGithubPRWatcher(config))
		case ConnectorIRC:
			conns = append(conns, connectors.NewIRC(config))
		case ConnectorTwitter:
			cc, err := connectors.NewTwitterConnector(config)
			if err != nil {
				xlog.Info("Error creating twitter connector", err)
				continue
			}
			conns = append(conns, cc)
		case ConnectorMatrix:
			conns = append(conns, connectors.NewMatrix(config))
		case ConnectorEmail:
			conns = append(conns, connectors.NewEmail(config))
		}
	}
	return conns
}

func ConnectorsConfigMeta() []config.FieldGroup {
	return []config.FieldGroup{
		{
			Name:   "discord",
			Label:  "Discord",
			Fields: connectors.DiscordConfigMeta(),
		},
		{
			Name:   "slack",
			Label:  "Slack",
			Fields: connectors.SlackConfigMeta(),
		},
		{
			Name:   "telegram",
			Label:  "Telegram",
			Fields: connectors.TelegramConfigMeta(),
		},
		{
			Name:   "github-issues",
			Label:  "GitHub Issues",
			Fields: connectors.GithubIssueConfigMeta(),
		},
		{
			Name:   "github-prs",
			Label:  "GitHub PRs",
			Fields: connectors.GithubPRConfigMeta(),
		},
		{
			Name:   "irc",
			Label:  "IRC",
			Fields: connectors.IRCConfigMeta(),
		},
		{
			Name:   "twitter",
			Label:  "Twitter",
			Fields: connectors.TwitterConfigMeta(),
		},
		{
			Name:   "matrix",
			Label:  "Matrix",
			Fields: connectors.MatrixConfigMeta(),
		},
		{
			Name:   "email",
			Label:  "Email",
			Fields: connectors.EmailConfigMeta(),
		},
	}
}

// ConnectorStatusEntry is a single connector's status report for the admin UI.
type ConnectorStatusEntry struct {
	Type          string            `json:"type"`
	Status        string            `json:"status"` // "ok", "misconfigured", "unknown_type"
	Reason        string            `json:"reason,omitempty"`
	MissingFields []string          `json:"missing_fields,omitempty"`
	LastError     *string           `json:"last_error"`
	Config        map[string]string `json:"config,omitempty"`
}

// connectorRequiredFields lists the config keys that must be non-empty for each connector type.
var connectorRequiredFields = map[string][]string{
	ConnectorSlack:        {"appToken", "botToken"},
	ConnectorDiscord:      {"token"},
	ConnectorTelegram:     {"token"},
	ConnectorTwitter:      {"token", "botUsername"},
	ConnectorIRC:          {"server", "port", "nickname", "channel"},
	ConnectorMatrix:       {"homeserverURL", "userID", "accessToken"},
	ConnectorEmail:        {"smtpServer", "imapServer", "username", "password", "email", "name"},
	ConnectorGithubIssues: {"token", "repository", "owner"},
	ConnectorGithubPRs:    {"token", "repository", "owner"},
}

// connectorSensitiveFields lists config keys that hold secrets and must be masked in API responses.
var connectorSensitiveFields = map[string][]string{
	ConnectorSlack:        {"appToken", "botToken"},
	ConnectorDiscord:      {"token"},
	ConnectorTelegram:     {"token"},
	ConnectorTwitter:      {"token"},
	ConnectorMatrix:       {"accessToken"},
	ConnectorEmail:        {"username", "password"},
	ConnectorGithubIssues: {"token"},
	ConnectorGithubPRs:    {"token"},
}

// maskValue replaces a sensitive value with "****" + last 4 characters.
// If the value is 4 characters or shorter, only "****" is returned.
func maskValue(v string) string {
	const mask = "****"
	if len(v) <= 4 {
		return mask
	}
	return mask + v[len(v)-4:]
}

// isSensitive reports whether key is a sensitive field for the given connector type.
func isSensitive(connectorType, key string) bool {
	for _, s := range connectorSensitiveFields[connectorType] {
		if s == key {
			return true
		}
	}
	return false
}

// ConnectorStatus inspects every connector in cfg and returns a status entry for each.
// It does NOT contact any external service.
func ConnectorStatus(cfg *state.AgentConfig) []ConnectorStatusEntry {
	entries := make([]ConnectorStatusEntry, 0, len(cfg.Connector))

	for _, c := range cfg.Connector {
		entry := ConnectorStatusEntry{
			Type:      c.Type,
			LastError: nil, // reserved for future runtime error tracking
		}

		// Check whether the type is known.
		requiredFields, known := connectorRequiredFields[c.Type]
		if !known {
			entry.Status = "unknown_type"
			entry.Reason = fmt.Sprintf("unknown connector type %q", c.Type)
			entries = append(entries, entry)
			continue
		}

		// Parse the opaque JSON config string.
		var rawConfig map[string]string
		if err := json.Unmarshal([]byte(c.Config), &rawConfig); err != nil {
			entry.Status = "misconfigured"
			entry.Reason = fmt.Sprintf("invalid config JSON: %v", err)
			entries = append(entries, entry)
			continue
		}

		// Check required fields.
		var missing []string
		for _, field := range requiredFields {
			if rawConfig[field] == "" {
				missing = append(missing, field)
			}
		}

		// Build masked config.
		masked := make(map[string]string, len(rawConfig))
		for k, v := range rawConfig {
			if isSensitive(c.Type, k) {
				masked[k] = maskValue(v)
			} else {
				masked[k] = v
			}
		}

		if len(missing) > 0 {
			entry.Status = "misconfigured"
			entry.Reason = fmt.Sprintf("missing required fields: %v", missing)
			entry.MissingFields = missing
		} else {
			entry.Status = "ok"
		}
		entry.Config = masked

		entries = append(entries, entry)
	}

	return entries
}
