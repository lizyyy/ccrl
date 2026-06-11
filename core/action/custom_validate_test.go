package action_test

import (
	. "github.com/mudler/LocalAGI/core/action"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("ValidateCustom", func() {
	validCode := `
import "fmt"

func Run(config map[string]interface{}) (string, map[string]interface{}, error) {
	return fmt.Sprintf("hello"), map[string]interface{}{}, nil
}

func Definition() map[string][]string {
	return map[string][]string{
		"name": {"string", "A name"},
	}
}

func RequiredFields() []string {
	return []string{"name"}
}
`

	It("validates correct code without error", func() {
		err := ValidateCustom(map[string]string{
			"code": validCode,
			"name": "valid_action",
		})
		Expect(err).NotTo(HaveOccurred())
	})

	Context("syntax errors", func() {
		It("rejects code that does not compile", func() {
			err := ValidateCustom(map[string]string{
				"code": `func Run(config map[string]interface{}) (string, map[string]interface{}, error {
					// missing closing paren – syntax error
					return "", nil, nil
				}`,
				"name": "broken",
			})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("syntax error"))
		})

		It("rejects completely invalid Go source", func() {
			err := ValidateCustom(map[string]string{
				"code": "this is not go code at all",
				"name": "garbage",
			})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("syntax error"))
		})
	})

	Context("missing required functions", func() {
		It("rejects code without Definition()", func() {
			code := `
func Run(config map[string]interface{}) (string, map[string]interface{}, error) {
	return "", map[string]interface{}{}, nil
}
func RequiredFields() []string { return nil }
`
			err := ValidateCustom(map[string]string{"code": code, "name": "no_def"})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("Definition"))
		})

		It("rejects code without RequiredFields()", func() {
			code := `
func Run(config map[string]interface{}) (string, map[string]interface{}, error) {
	return "", map[string]interface{}{}, nil
}
func Definition() map[string][]string { return map[string][]string{} }
`
			err := ValidateCustom(map[string]string{"code": code, "name": "no_req"})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("RequiredFields"))
		})

		It("rejects code without Run()", func() {
			code := `
func Definition() map[string][]string { return map[string][]string{} }
func RequiredFields() []string { return nil }
`
			err := ValidateCustom(map[string]string{"code": code, "name": "no_run"})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("Run"))
		})
	})

	Context("Init is not executed", func() {
		It("does not call Init during validation", func() {
			// This code has an Init that would panic if called.
			// ValidateCustom must succeed because Init should NOT run.
			code := `
func Init(configuration string) error {
	panic("Init must not be called during validation")
}

func Run(config map[string]interface{}) (string, map[string]interface{}, error) {
	return "ok", map[string]interface{}{}, nil
}

func Definition() map[string][]string {
	return map[string][]string{}
}

func RequiredFields() []string { return nil }
`
			err := ValidateCustom(map[string]string{"code": code, "name": "no_init"})
			Expect(err).NotTo(HaveOccurred())
		})
	})
})
