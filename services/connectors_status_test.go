package services_test

import (
	"encoding/json"

	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/LocalAGI/services"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("ConnectorStatus", func() {

	It("returns an empty slice when the agent has no connectors", func() {
		cfg := &state.AgentConfig{}
		entries := services.ConnectorStatus(cfg)
		Expect(entries).To(BeEmpty())
	})

	Context("bad JSON", func() {
		It("reports misconfigured when config is not valid JSON", func() {
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "slack", Config: `{not-json`},
				},
			}
			entries := services.ConnectorStatus(cfg)
			Expect(entries).To(HaveLen(1))
			Expect(entries[0].Type).To(Equal("slack"))
			Expect(entries[0].Status).To(Equal("misconfigured"))
			Expect(entries[0].Reason).To(ContainSubstring("invalid config JSON"))
			Expect(entries[0].Config).To(BeNil())
		})

		It("reports misconfigured when config is an empty string", func() {
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "telegram", Config: ""},
				},
			}
			entries := services.ConnectorStatus(cfg)
			Expect(entries).To(HaveLen(1))
			Expect(entries[0].Status).To(Equal("misconfigured"))
			Expect(entries[0].Reason).To(ContainSubstring("invalid config JSON"))
		})
	})

	Context("missing required fields", func() {
		It("lists missing fields for a partially configured slack connector", func() {
			configJSON, _ := json.Marshal(map[string]string{
				"appToken": "xapp-1-ABCDEF-123456",
				// botToken is missing
			})
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "slack", Config: string(configJSON)},
				},
			}
			entries := services.ConnectorStatus(cfg)
			Expect(entries).To(HaveLen(1))
			Expect(entries[0].Status).To(Equal("misconfigured"))
			Expect(entries[0].MissingFields).To(ContainElement("botToken"))
			Expect(entries[0].Reason).To(ContainSubstring("missing required fields"))
		})

		It("lists missing fields for IRC with all fields empty", func() {
			configJSON, _ := json.Marshal(map[string]string{})
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "irc", Config: string(configJSON)},
				},
			}
			entries := services.ConnectorStatus(cfg)
			Expect(entries).To(HaveLen(1))
			Expect(entries[0].Status).To(Equal("misconfigured"))
			Expect(entries[0].MissingFields).To(ConsistOf("server", "port", "nickname", "channel"))
		})
	})

	Context("unknown type", func() {
		It("reports unknown_type for an unrecognised connector type", func() {
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "whatsapp", Config: `{"token":"abc"}`},
				},
			}
			entries := services.ConnectorStatus(cfg)
			Expect(entries).To(HaveLen(1))
			Expect(entries[0].Type).To(Equal("whatsapp"))
			Expect(entries[0].Status).To(Equal("unknown_type"))
			Expect(entries[0].Reason).To(ContainSubstring("unknown connector type"))
			Expect(entries[0].Config).To(BeNil())
		})
	})

	Context("sensitive field masking", func() {
		It("masks slack tokens but preserves non-sensitive fields", func() {
			configJSON, _ := json.Marshal(map[string]string{
				"appToken":  "xapp-1-ABCDEFGH-12345678",
				"botToken":  "xoxb-secret-bot-token-value",
				"channelID": "C0123CHANNEL",
			})
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "slack", Config: string(configJSON)},
				},
			}
			entries := services.ConnectorStatus(cfg)
			Expect(entries).To(HaveLen(1))
			Expect(entries[0].Status).To(Equal("ok"))

			masked := entries[0].Config
			// Sensitive fields must be masked
			Expect(masked["appToken"]).To(Equal("****5678"))
			Expect(masked["botToken"]).To(Equal("****alue"))
			// Non-sensitive field must be visible
			Expect(masked["channelID"]).To(Equal("C0123CHANNEL"))
		})

		It("masks email password and username", func() {
			configJSON, _ := json.Marshal(map[string]string{
				"smtpServer": "smtp.example.com",
				"imapServer": "imap.example.com",
				"username":   "user@example.com",
				"password":   "super-secret-password",
				"email":      "bot@example.com",
				"name":       "Bot",
			})
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "email", Config: string(configJSON)},
				},
			}
			entries := services.ConnectorStatus(cfg)
			Expect(entries).To(HaveLen(1))
			Expect(entries[0].Status).To(Equal("ok"))

			masked := entries[0].Config
			Expect(masked["password"]).To(Equal("****word"))
			Expect(masked["username"]).To(Equal("****.com"))
			// Non-sensitive fields visible
			Expect(masked["smtpServer"]).To(Equal("smtp.example.com"))
			Expect(masked["email"]).To(Equal("bot@example.com"))
		})

		It("masks github token", func() {
			configJSON, _ := json.Marshal(map[string]string{
				"token":      "ghp_1234567890abcdefghij",
				"repository": "myrepo",
				"owner":      "myorg",
			})
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "github-issues", Config: string(configJSON)},
				},
			}
			entries := services.ConnectorStatus(cfg)
			Expect(entries).To(HaveLen(1))
			Expect(entries[0].Status).To(Equal("ok"))
			Expect(entries[0].Config["token"]).To(Equal("****ghij"))
			Expect(entries[0].Config["repository"]).To(Equal("myrepo"))
		})

		It("uses **** for very short sensitive values", func() {
			configJSON, _ := json.Marshal(map[string]string{
				"token": "ab", // shorter than 4 chars
			})
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "telegram", Config: string(configJSON)},
				},
			}
			entries := services.ConnectorStatus(cfg)
			Expect(entries).To(HaveLen(1))
			Expect(entries[0].Config["token"]).To(Equal("****"))
		})

		It("never returns raw token values in the response", func() {
			secretToken := "VERY-SECRET-TOKEN-DO-NOT-LEAK"
			configJSON, _ := json.Marshal(map[string]string{
				"token":          secretToken,
				"defaultChannel": "general",
			})
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "discord", Config: string(configJSON)},
				},
			}
			entries := services.ConnectorStatus(cfg)
			// Serialize the entire response to JSON and verify the raw secret is absent.
			raw, err := json.Marshal(entries)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(raw)).NotTo(ContainSubstring(secretToken))
		})
	})

	Context("ok case", func() {
		It("returns ok for a fully configured telegram connector", func() {
			configJSON, _ := json.Marshal(map[string]string{
				"token": "123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11",
			})
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "telegram", Config: string(configJSON)},
				},
			}
			entries := services.ConnectorStatus(cfg)
			Expect(entries).To(HaveLen(1))
			Expect(entries[0].Type).To(Equal("telegram"))
			Expect(entries[0].Status).To(Equal("ok"))
			Expect(entries[0].MissingFields).To(BeEmpty())
			Expect(entries[0].Reason).To(BeEmpty())
			Expect(entries[0].LastError).To(BeNil())
			Expect(entries[0].Config["token"]).To(HavePrefix("****"))
		})

		It("handles multiple connectors in one agent", func() {
			slackConfig, _ := json.Marshal(map[string]string{
				"appToken": "xapp-token",
				"botToken": "xoxb-token",
			})
			ircConfig, _ := json.Marshal(map[string]string{
				"server":   "irc.libera.chat",
				"port":     "6697",
				"nickname": "mybot",
				"channel":  "#dev",
			})
			cfg := &state.AgentConfig{
				Connector: []state.ConnectorConfig{
					{Type: "slack", Config: string(slackConfig)},
					{Type: "irc", Config: string(ircConfig)},
				},
			}
			entries := services.ConnectorStatus(cfg)
			Expect(entries).To(HaveLen(2))
			Expect(entries[0].Type).To(Equal("slack"))
			Expect(entries[0].Status).To(Equal("ok"))
			Expect(entries[1].Type).To(Equal("irc"))
			Expect(entries[1].Status).To(Equal("ok"))
			// IRC has no sensitive fields, so all fields visible
			Expect(entries[1].Config["server"]).To(Equal("irc.libera.chat"))
		})
	})
})
