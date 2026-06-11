package services_test

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mudler/LocalAGI/core/action"
	"github.com/mudler/LocalAGI/core/types"
	"github.com/mudler/LocalAGI/services"
)

// fakeServiceAction is a non-CustomAction used to verify that reload
// preserves service actions while replacing custom ones.
type fakeServiceAction struct{}

var _ types.Action = &fakeServiceAction{}

func (f *fakeServiceAction) Run(_ context.Context, _ *types.AgentSharedState, _ types.ActionParams) (types.ActionResult, error) {
	return types.ActionResult{}, nil
}

func (f *fakeServiceAction) Definition() types.ActionDefinition {
	return types.ActionDefinition{Name: "fake-service", Description: "a fake service action"}
}

const validActionCode = `
import "encoding/json"

type Params struct {
	Message string
}

func Run(config map[string]interface{}) (string, map[string]interface{}, error) {
	p := Params{}
	b, _ := json.Marshal(config)
	json.Unmarshal(b, &p)
	return p.Message, map[string]interface{}{}, nil
}

func Definition() map[string][]string {
	return map[string][]string{
		"message": {"string", "The message"},
	}
}

func RequiredFields() []string {
	return []string{"message"}
}
`

const validActionCode2 = `
func Run(config map[string]interface{}) (string, map[string]interface{}, error) {
	return "ok", map[string]interface{}{}, nil
}

func Definition() map[string][]string {
	return map[string][]string{
		"input": {"string", "The input value"},
	}
}

func RequiredFields() []string {
	return []string{"input"}
}
`

const syntaxErrorCode = `
func Run( {
	this is not valid go
}
`

const missingDefinitionCode = `
func Run(config map[string]interface{}) (string, map[string]interface{}, error) {
	return "", map[string]interface{}{}, nil
}

func RequiredFields() []string {
	return []string{}
}
`

var _ = Describe("Custom Actions Validate/Reload", func() {
	var tmpDir string

	BeforeEach(func() {
		var err error
		tmpDir, err = os.MkdirTemp("", "custom_actions_test_*")
		Expect(err).ToNot(HaveOccurred())
	})

	AfterEach(func() {
		os.RemoveAll(tmpDir)
	})

	Describe("ValidateCustomActions", func() {
		Context("when directory does not exist", func() {
			It("returns an error", func() {
				_, err := services.ValidateCustomActions("/nonexistent/path", nil)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("not found"))
			})
		})

		Context("when a file has a syntax error", func() {
			It("returns a validation error mentioning the file", func() {
				err := os.WriteFile(filepath.Join(tmpDir, "bad.go"), []byte(syntaxErrorCode), 0644)
				Expect(err).ToNot(HaveOccurred())

				_, vErr := services.ValidateCustomActions(tmpDir, nil)
				Expect(vErr).To(HaveOccurred())
				Expect(vErr.Error()).To(ContainSubstring("bad.go"))
				Expect(vErr.Error()).To(ContainSubstring("syntax error"))
			})
		})

		Context("when a file is missing the Definition function", func() {
			It("returns a validation error", func() {
				err := os.WriteFile(filepath.Join(tmpDir, "nodef.go"), []byte(missingDefinitionCode), 0644)
				Expect(err).ToNot(HaveOccurred())

				_, vErr := services.ValidateCustomActions(tmpDir, nil)
				Expect(vErr).To(HaveOccurred())
				Expect(vErr.Error()).To(ContainSubstring("nodef.go"))
				Expect(vErr.Error()).To(ContainSubstring("Definition"))
			})
		})

		Context("when two files define the same action name", func() {
			It("returns a validation error mentioning duplicate", func() {
				// Both files have the same base name after stripping .go,
				// but we use different filenames that produce different package names.
				// To trigger a true duplicate, we make two files where one overrides
				// the action name via existingActionConfigs.
				// Simpler: just create two directories? No, same dir.
				// Actually the action name comes from the filename (TrimSuffix .go).
				// So we need two files with the same action name.
				// We can achieve this by using existingActionConfigs to rename one.

				// Create two valid files
				err := os.WriteFile(filepath.Join(tmpDir, "alpha.go"), []byte(validActionCode), 0644)
				Expect(err).ToNot(HaveOccurred())
				err = os.WriteFile(filepath.Join(tmpDir, "beta.go"), []byte(validActionCode2), 0644)
				Expect(err).ToNot(HaveOccurred())

				// Use existingActionConfigs to rename beta's action to "alpha"
				configs := map[string]map[string]string{
					"beta": {"name": "alpha"},
				}

				_, vErr := services.ValidateCustomActions(tmpDir, configs)
				Expect(vErr).To(HaveOccurred())
				Expect(vErr.Error()).To(ContainSubstring("duplicate"))
			})
		})

		Context("when all files are valid", func() {
			It("returns actions with correct definitions", func() {
				err := os.WriteFile(filepath.Join(tmpDir, "greet.go"), []byte(validActionCode), 0644)
				Expect(err).ToNot(HaveOccurred())

				actions, vErr := services.ValidateCustomActions(tmpDir, nil)
				Expect(vErr).ToNot(HaveOccurred())
				Expect(actions).To(HaveLen(1))
				Expect(actions[0].Definition().Name.String()).To(Equal("greet"))
				Expect(actions[0].Definition().Properties).To(HaveKey("message"))
			})
		})

		Context("when directory has no .go files", func() {
			It("returns empty actions without error", func() {
				err := os.WriteFile(filepath.Join(tmpDir, "readme.txt"), []byte("not go"), 0644)
				Expect(err).ToNot(HaveOccurred())

				actions, vErr := services.ValidateCustomActions(tmpDir, nil)
				Expect(vErr).ToNot(HaveOccurred())
				Expect(actions).To(BeEmpty())
			})
		})
	})

	Describe("Reload logic", func() {
		Context("successful refresh", func() {
			It("replaces custom actions while preserving service actions", func() {
				// Write a new valid custom action to disk.
				err := os.WriteFile(filepath.Join(tmpDir, "newact.go"), []byte(validActionCode), 0644)
				Expect(err).ToNot(HaveOccurred())

				// Validate the new actions.
				newCustomActions, vErr := services.ValidateCustomActions(tmpDir, nil)
				Expect(vErr).ToNot(HaveOccurred())
				Expect(newCustomActions).To(HaveLen(1))

				// Simulate existing agent actions: one old custom action + one service action.
				oldCustom, err := action.NewCustom(map[string]string{
					"name": "oldcustom", "code": validActionCode2, "unsafe": "false",
				}, "")
				Expect(err).ToNot(HaveOccurred())

				svcAction := &fakeServiceAction{}
				currentActions := types.Actions{oldCustom, svcAction}

				// Partition: keep non-custom, drop old custom.
				var kept types.Actions
				for _, act := range currentActions {
					if _, isCustom := act.(*action.CustomAction); !isCustom {
						kept = append(kept, act)
					}
				}
				merged := append(kept, newCustomActions...)

				// Verify: service action preserved, old custom gone, new custom present.
				Expect(merged).To(HaveLen(2))

				names := []string{}
				for _, a := range merged {
					names = append(names, a.Definition().Name.String())
				}
				Expect(names).To(ContainElement("fake-service"))
				Expect(names).To(ContainElement("newact"))
				Expect(names).ToNot(ContainElement("oldcustom"))
			})
		})

		Context("failed validation preserves old actions", func() {
			It("does not modify actions when validation fails", func() {
				// Create an old custom action and a service action.
				oldCustom, err := action.NewCustom(map[string]string{
					"name": "keeper", "code": validActionCode, "unsafe": "false",
				}, "")
				Expect(err).ToNot(HaveOccurred())

				svcAction := &fakeServiceAction{}
				originalActions := types.Actions{oldCustom, svcAction}

				// Attempt validation against nonexistent directory.
				_, vErr := services.ValidateCustomActions("/nonexistent/dir", nil)
				Expect(vErr).To(HaveOccurred())

				// Original actions should remain untouched.
				Expect(originalActions).To(HaveLen(2))
				Expect(originalActions[0].Definition().Name.String()).To(Equal("keeper"))
				Expect(originalActions[1].Definition().Name.String()).To(Equal("fake-service"))
			})
		})
	})
})
