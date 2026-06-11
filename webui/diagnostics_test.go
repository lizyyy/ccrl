package webui

import (
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/LocalAGI/pkg/config"
)

var _ = Describe("Action Diagnostics", func() {

	// Shared schemas for tests — mirrors a subset of services.DefaultActions.
	schemas := []config.FieldGroup{
		{
			Name:  "search",
			Label: "Search",
			Fields: []config.Field{
				{Name: "results", Type: config.FieldTypeNumber, Required: false},
			},
		},
		{
			Name:  "github-pr-creator",
			Label: "GitHub PR Creator",
			Fields: []config.Field{
				{Name: "token", Type: config.FieldTypeText, Required: true},
				{Name: "repository", Type: config.FieldTypeText, Required: true},
				{Name: "owner", Type: config.FieldTypeText, Required: true},
			},
		},
		{
			Name:  "send-mail",
			Label: "Send Mail",
			Fields: []config.Field{
				{Name: "smtpHost", Type: config.FieldTypeText, Required: true},
				{Name: "smtpPort", Type: config.FieldTypeText, Required: true},
				{Name: "username", Type: config.FieldTypeText, Required: true},
				{Name: "password", Type: config.FieldTypeText, Required: true},
			},
		},
		{
			Name:   "scraper",
			Label:  "Scraper",
			Fields: []config.Field{},
		},
	}

	Describe("diagnoseActions", func() {

		It("should report an available action when all required fields are present", func() {
			actions := []state.ActionsConfig{
				{
					Name:   "search",
					Config: `{"results":"5"}`,
				},
			}
			results := diagnoseActions(actions, schemas)
			Expect(results).To(HaveLen(1))
			Expect(results[0].Name).To(Equal("search"))
			Expect(results[0].Available).To(BeTrue())
			Expect(results[0].Reasons).To(BeEmpty())
			Expect(results[0].ConfigFields).To(HaveKeyWithValue("results", "5"))
		})

		It("should report unknown action", func() {
			actions := []state.ActionsConfig{
				{
					Name:   "does-not-exist",
					Config: `{}`,
				},
			}
			results := diagnoseActions(actions, schemas)
			Expect(results).To(HaveLen(1))
			Expect(results[0].Name).To(Equal("does-not-exist"))
			Expect(results[0].Available).To(BeFalse())
			Expect(results[0].Reasons).To(ConsistOf("unknown action"))
		})

		It("should report bad JSON config", func() {
			actions := []state.ActionsConfig{
				{
					Name:   "search",
					Config: `not-valid-json`,
				},
			}
			results := diagnoseActions(actions, schemas)
			Expect(results).To(HaveLen(1))
			Expect(results[0].Available).To(BeFalse())
			Expect(results[0].Reasons).To(HaveLen(1))
			Expect(results[0].Reasons[0]).To(ContainSubstring("bad JSON"))
		})

		It("should report missing required fields", func() {
			actions := []state.ActionsConfig{
				{
					Name:   "send-mail",
					Config: `{"smtpHost":"mail.example.com"}`,
				},
			}
			results := diagnoseActions(actions, schemas)
			Expect(results).To(HaveLen(1))
			Expect(results[0].Available).To(BeFalse())
			Expect(results[0].Reasons).To(ContainElements(
				"missing required field: smtpPort",
				"missing required field: username",
				"missing required field: password",
			))
			// smtpHost is present, so it should not appear in reasons
			for _, r := range results[0].Reasons {
				Expect(r).NotTo(ContainSubstring("smtpHost"))
			}
		})

		It("should redact sensitive field values in configFields", func() {
			actions := []state.ActionsConfig{
				{
					Name:   "github-pr-creator",
					Config: `{"token":"ghp_super_secret_token_123","repository":"myrepo","owner":"myowner"}`,
				},
			}
			results := diagnoseActions(actions, schemas)
			Expect(results).To(HaveLen(1))

			// token should be redacted
			Expect(results[0].ConfigFields).To(HaveKeyWithValue("token", "***"))
			// non-sensitive fields should be preserved
			Expect(results[0].ConfigFields).To(HaveKeyWithValue("repository", "myrepo"))
			Expect(results[0].ConfigFields).To(HaveKeyWithValue("owner", "myowner"))

			// The raw secret must not appear anywhere in the serialized response
			raw, _ := json.Marshal(results)
			Expect(string(raw)).NotTo(ContainSubstring("ghp_super_secret_token_123"))
		})

		It("should handle empty config for action with required fields", func() {
			actions := []state.ActionsConfig{
				{
					Name:   "github-pr-creator",
					Config: `{}`,
				},
			}
			results := diagnoseActions(actions, schemas)
			Expect(results).To(HaveLen(1))
			Expect(results[0].Available).To(BeFalse())
			Expect(results[0].Reasons).To(HaveLen(3))
		})

		It("should handle empty config string", func() {
			actions := []state.ActionsConfig{
				{
					Name:   "github-pr-creator",
					Config: "",
				},
			}
			results := diagnoseActions(actions, schemas)
			Expect(results).To(HaveLen(1))
			Expect(results[0].Available).To(BeFalse())
		})

		It("should report available for action with no required fields", func() {
			actions := []state.ActionsConfig{
				{
					Name:   "scraper",
					Config: `{}`,
				},
			}
			results := diagnoseActions(actions, schemas)
			Expect(results).To(HaveLen(1))
			Expect(results[0].Available).To(BeTrue())
			Expect(results[0].Reasons).To(BeEmpty())
		})

		It("should handle multiple actions in one call", func() {
			actions := []state.ActionsConfig{
				{Name: "search", Config: `{"results":"3"}`},
				{Name: "unknown-thing", Config: `{}`},
				{Name: "send-mail", Config: `{"smtpHost":"h"}`},
			}
			results := diagnoseActions(actions, schemas)
			Expect(results).To(HaveLen(3))
			Expect(results[0].Available).To(BeTrue())
			Expect(results[1].Available).To(BeFalse())
			Expect(results[1].Reasons).To(ConsistOf("unknown action"))
			Expect(results[2].Available).To(BeFalse())
		})
	})

	Describe("isSensitiveField", func() {
		It("should detect token fields", func() {
			Expect(isSensitiveField("token")).To(BeTrue())
			Expect(isSensitiveField("githubToken")).To(BeTrue())
			Expect(isSensitiveField("appToken")).To(BeTrue())
		})

		It("should detect password fields", func() {
			Expect(isSensitiveField("password")).To(BeTrue())
			Expect(isSensitiveField("smtpPassword")).To(BeTrue())
		})

		It("should detect key fields (case-insensitive)", func() {
			Expect(isSensitiveField("apiKey")).To(BeTrue())
			Expect(isSensitiveField("APIKEY")).To(BeTrue())
			Expect(isSensitiveField("privateKey")).To(BeTrue())
		})

		It("should detect secret fields", func() {
			Expect(isSensitiveField("clientSecret")).To(BeTrue())
		})

		It("should not flag non-sensitive fields", func() {
			Expect(isSensitiveField("repository")).To(BeFalse())
			Expect(isSensitiveField("smtpHost")).To(BeFalse())
			Expect(isSensitiveField("results")).To(BeFalse())
			Expect(isSensitiveField("owner")).To(BeFalse())
		})
	})

	Describe("redactConfig", func() {
		It("should redact only sensitive values", func() {
			cfg := map[string]string{
				"token":      "secret123",
				"password":   "pass456",
				"repository": "myrepo",
				"owner":      "me",
			}
			redacted := redactConfig(cfg)
			Expect(redacted["token"]).To(Equal("***"))
			Expect(redacted["password"]).To(Equal("***"))
			Expect(redacted["repository"]).To(Equal("myrepo"))
			Expect(redacted["owner"]).To(Equal("me"))
		})

		It("should return a new map (not modify the original)", func() {
			cfg := map[string]string{"token": "secret"}
			redacted := redactConfig(cfg)
			Expect(redacted["token"]).To(Equal("***"))
			Expect(cfg["token"]).To(Equal("secret")) // original unchanged
		})
	})
})
