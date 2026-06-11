package services

import (
	"strings"
	"testing"

	"github.com/mudler/LocalAGI/core/state"
)

func TestRedactValue(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", "***"},
		{"short_3", "abc", "***"},
		{"short_7", "abcdefg", "***"},
		{"exactly_8", "abcdefgh", "abcd***"},
		{"long_token", "xoxb-1234567890-abcdef", "xoxb***"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RedactValue(tt.input)
			if got != tt.want {
				t.Errorf("RedactValue(%q) = %q, want %q", tt.input, got, tt.want)
			}
			// Must never contain the original value when non-trivial
			if len(tt.input) >= 8 && got == tt.input {
				t.Errorf("RedactValue did not redact %q", tt.input)
			}
		})
	}
}

func TestValidateConnectorConfig_BadJSON(t *testing.T) {
	cc := state.ConnectorConfig{
		Type:   "slack",
		Config: `{not valid json`,
	}

	cs := ValidateConnectorConfig(cc)

	if cs.Status != "invalid_config" {
		t.Errorf("expected status 'invalid_config', got %q", cs.Status)
	}
	if cs.Reason == "" {
		t.Error("expected non-empty reason for bad JSON")
	}
	if cs.Configured {
		t.Error("expected Configured=false for bad JSON")
	}
}

func TestValidateConnectorConfig_EmptyConfig(t *testing.T) {
	cc := state.ConnectorConfig{
		Type:   "slack",
		Config: `{}`,
	}

	cs := ValidateConnectorConfig(cc)

	if cs.Status != "misconfigured" {
		t.Errorf("expected status 'misconfigured', got %q", cs.Status)
	}
	if len(cs.MissingFields) != 2 {
		t.Errorf("expected 2 missing fields for slack, got %d: %v", len(cs.MissingFields), cs.MissingFields)
	}
	// appToken and botToken should be missing
	missing := map[string]bool{}
	for _, f := range cs.MissingFields {
		missing[f] = true
	}
	if !missing["appToken"] || !missing["botToken"] {
		t.Errorf("expected appToken and botToken missing, got %v", cs.MissingFields)
	}
}

func TestValidateConnectorConfig_UnknownType(t *testing.T) {
	cc := state.ConnectorConfig{
		Type:   "carrier-pigeon",
		Config: `{"key":"value"}`,
	}

	cs := ValidateConnectorConfig(cc)

	if cs.Status != "unknown_type" {
		t.Errorf("expected status 'unknown_type', got %q", cs.Status)
	}
	if !strings.Contains(cs.Reason, "carrier-pigeon") {
		t.Errorf("expected reason to mention the type, got %q", cs.Reason)
	}
}

func TestValidateConnectorConfig_OK(t *testing.T) {
	cc := state.ConnectorConfig{
		Type:   "slack",
		Config: `{"appToken":"xapp-long-token-value","botToken":"xoxb-long-token-value","channelID":"C12345"}`,
	}

	cs := ValidateConnectorConfig(cc)

	if cs.Status != "ok" {
		t.Errorf("expected status 'ok', got %q", cs.Status)
	}
	if len(cs.MissingFields) != 0 {
		t.Errorf("expected no missing fields, got %v", cs.MissingFields)
	}
	if !cs.Configured {
		t.Error("expected Configured=true")
	}
}

func TestValidateConnectorConfig_Redaction(t *testing.T) {
	tests := []struct {
		name          string
		connType      string
		config        string
		sensitiveKeys []string
		publicKeys    []string
	}{
		{
			name:          "slack tokens redacted",
			connType:      "slack",
			config:        `{"appToken":"xapp-very-secret-token","botToken":"xoxb-very-secret-token","channelID":"C12345"}`,
			sensitiveKeys: []string{"appToken", "botToken"},
			publicKeys:    []string{"channelID"},
		},
		{
			name:          "telegram token redacted",
			connType:      "telegram",
			config:        `{"token":"123456789:ABCdefGHIjklMNOpqrsTUVwxyz","admins":"admin1"}`,
			sensitiveKeys: []string{"token"},
			publicKeys:    []string{"admins"},
		},
		{
			name:          "discord token redacted",
			connType:      "discord",
			config:        `{"token":"MTA5NjE4OTk3.very-secret","defaultChannel":"general"}`,
			sensitiveKeys: []string{"token"},
			publicKeys:    []string{"defaultChannel"},
		},
		{
			name:          "matrix accessToken redacted",
			connType:      "matrix",
			config:        `{"homeserverURL":"http://localhost:8008","userID":"@bot:localhost","accessToken":"syt_secret_token_value","roomID":"!abc:localhost"}`,
			sensitiveKeys: []string{"accessToken"},
			publicKeys:    []string{"homeserverURL", "userID", "roomID"},
		},
		{
			name:          "email password redacted",
			connType:      "email",
			config:        `{"smtpServer":"smtp.example.com:587","imapServer":"imap.example.com:993","username":"bot@example.com","name":"Bot","password":"super-secret-password","email":"bot@example.com"}`,
			sensitiveKeys: []string{"password"},
			publicKeys:    []string{"smtpServer", "imapServer", "username", "name", "email"},
		},
		{
			name:          "github-issues token redacted",
			connType:      "github-issues",
			config:        `{"token":"ghp_1234567890abcdef","repository":"myrepo","owner":"myorg"}`,
			sensitiveKeys: []string{"token"},
			publicKeys:    []string{"repository", "owner"},
		},
		{
			name:          "github-prs token redacted",
			connType:      "github-prs",
			config:        `{"token":"ghp_1234567890abcdef","repository":"myrepo","owner":"myorg"}`,
			sensitiveKeys: []string{"token"},
			publicKeys:    []string{"repository", "owner"},
		},
		{
			name:          "twitter token redacted",
			connType:      "twitter",
			config:        `{"token":"AAAAAA-very-long-bearer-token","botUsername":"mybot"}`,
			sensitiveKeys: []string{"token"},
			publicKeys:    []string{"botUsername"},
		},
		{
			name:          "irc no redaction needed",
			connType:      "irc",
			config:        `{"server":"irc.libera.chat","port":"6697","nickname":"bot","channel":"#test"}`,
			sensitiveKeys: []string{},
			publicKeys:    []string{"server", "port", "nickname", "channel"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cc := state.ConnectorConfig{Type: tt.connType, Config: tt.config}
			cs := ValidateConnectorConfig(cc)

			// Sensitive fields must be redacted (not contain full original values)
			for _, key := range tt.sensitiveKeys {
				val, exists := cs.Config[key]
				if !exists {
					t.Errorf("expected redacted key %q in config", key)
					continue
				}
				if !strings.Contains(val, "***") {
					t.Errorf("sensitive key %q should contain '***', got %q", key, val)
				}
			}

			// Public fields must be preserved as-is
			for _, key := range tt.publicKeys {
				val, exists := cs.Config[key]
				if !exists {
					t.Errorf("expected key %q in config", key)
					continue
				}
				if strings.Contains(val, "***") {
					t.Errorf("public key %q should not be redacted, got %q", key, val)
				}
			}
		})
	}
}

func TestValidateConnectorConfig_MissingFields_AllConnectors(t *testing.T) {
	// Each known connector type with empty config should report missing fields
	for connType, requiredFields := range connectorRequiredFields {
		t.Run(connType, func(t *testing.T) {
			cc := state.ConnectorConfig{Type: connType, Config: `{}`}
			cs := ValidateConnectorConfig(cc)

			if cs.Status != "misconfigured" {
				t.Errorf("[%s] expected status 'misconfigured', got %q", connType, cs.Status)
			}
			if len(cs.MissingFields) != len(requiredFields) {
				t.Errorf("[%s] expected %d missing fields, got %d: %v",
					connType, len(requiredFields), len(cs.MissingFields), cs.MissingFields)
			}
		})
	}
}

func TestValidateConnectorConfig_WhitespaceOnlyField(t *testing.T) {
	cc := state.ConnectorConfig{
		Type:   "telegram",
		Config: `{"token":"   "}`,
	}

	cs := ValidateConnectorConfig(cc)

	if cs.Status != "misconfigured" {
		t.Errorf("expected 'misconfigured' for whitespace-only token, got %q", cs.Status)
	}
	if len(cs.MissingFields) == 0 || cs.MissingFields[0] != "token" {
		t.Errorf("expected token in missing fields, got %v", cs.MissingFields)
	}
}

func TestGetAgentConnectorsStatus_MultipleConnectors(t *testing.T) {
	cfg := &state.AgentConfig{
		Name: "test-agent",
		Connector: []state.ConnectorConfig{
			{Type: "slack", Config: `{"appToken":"xapp-long-token-value","botToken":"xoxb-long-token-value"}`},
			{Type: "telegram", Config: `{}`},
			{Type: "unknown-type", Config: `{}`},
			{Type: "discord", Config: `{not valid`},
		},
	}

	result := GetAgentConnectorsStatus("test-agent", cfg)

	if result.Agent != "test-agent" {
		t.Errorf("expected agent name 'test-agent', got %q", result.Agent)
	}
	if len(result.Connectors) != 4 {
		t.Fatalf("expected 4 connector statuses, got %d", len(result.Connectors))
	}

	// Slack: fully configured
	if result.Connectors[0].Status != "ok" {
		t.Errorf("slack: expected 'ok', got %q", result.Connectors[0].Status)
	}
	// Telegram: missing token
	if result.Connectors[1].Status != "misconfigured" {
		t.Errorf("telegram: expected 'misconfigured', got %q", result.Connectors[1].Status)
	}
	// Unknown type
	if result.Connectors[2].Status != "unknown_type" {
		t.Errorf("unknown: expected 'unknown_type', got %q", result.Connectors[2].Status)
	}
	// Discord: bad JSON
	if result.Connectors[3].Status != "invalid_config" {
		t.Errorf("discord: expected 'invalid_config', got %q", result.Connectors[3].Status)
	}
}

func TestGetAgentConnectorsStatus_NoConnectors(t *testing.T) {
	cfg := &state.AgentConfig{Name: "empty-agent"}
	result := GetAgentConnectorsStatus("empty-agent", cfg)

	if result.Agent != "empty-agent" {
		t.Errorf("expected agent name 'empty-agent', got %q", result.Agent)
	}
	if len(result.Connectors) != 0 {
		t.Errorf("expected 0 connectors, got %d", len(result.Connectors))
	}
}

func TestRedactValue_NeverLeaksFullSecret(t *testing.T) {
	secrets := []string{
		"ghp_1234567890abcdefghij",
		"xoxb-12345678-abcdefgh",
		"syt_verylongsecrettokenvalue",
	}
	for _, s := range secrets {
		redacted := RedactValue(s)
		if redacted == s {
			t.Errorf("RedactValue returned original secret: %q", s)
		}
		// The redacted value must not contain the full original
		if strings.Contains(redacted, s) {
			t.Errorf("redacted value contains full secret: %q", redacted)
		}
		// Must end with ***
		if !strings.HasSuffix(redacted, "***") {
			t.Errorf("redacted value should end with '***', got %q", redacted)
		}
	}
}
