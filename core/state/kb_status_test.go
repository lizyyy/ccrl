package state_test

import (
	"github.com/mudler/LocalAGI/core/state"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("ComputeKBStatus", func() {
	It("returns disabled status when enable_kb is false", func() {
		config := &state.AgentConfig{
			EnableKnowledgeBase: false,
		}
		result := state.ComputeKBStatus(config, true, "")
		Expect(result.Enabled).To(BeFalse())
		Expect(result.Active).To(BeFalse())
		Expect(result.ProviderType).To(BeEmpty())
		Expect(result.AccessMode).To(BeEmpty())
		Expect(result.ResultLimit).To(Equal(0))
		Expect(result.UnavailableReason).To(BeEmpty())
	})

	It("reports tools access mode when kb_as_tools is enabled", func() {
		config := &state.AgentConfig{
			EnableKnowledgeBase: true,
			KBAsTools:           true,
			KBAutoSearch:        false,
		}
		result := state.ComputeKBStatus(config, true, "")
		Expect(result.Enabled).To(BeTrue())
		Expect(result.Active).To(BeTrue())
		Expect(result.AccessMode).To(Equal("tools"))
		Expect(result.ResultLimit).To(Equal(5))
	})

	It("reports external_localrag when per-agent LocalRAGURL is set", func() {
		config := &state.AgentConfig{
			EnableKnowledgeBase: true,
			LocalRAGURL:         "http://rag:8080",
		}
		result := state.ComputeKBStatus(config, true, "")
		Expect(result.ProviderType).To(Equal("external_localrag"))
		Expect(result.Active).To(BeTrue())
	})

	It("defaults result_limit to 5 when kb_results is not set", func() {
		config := &state.AgentConfig{
			EnableKnowledgeBase:  true,
			KnowledgeBaseResults: 0,
		}
		result := state.ComputeKBStatus(config, true, "")
		Expect(result.ResultLimit).To(Equal(5))
	})

	It("reports unavailable when KB is enabled but no RAG provider exists", func() {
		config := &state.AgentConfig{
			EnableKnowledgeBase: true,
		}
		result := state.ComputeKBStatus(config, false, "")
		Expect(result.Enabled).To(BeTrue())
		Expect(result.Active).To(BeFalse())
		Expect(result.UnavailableReason).To(Equal("no RAG provider configured"))
	})

	It("reports both access mode when auto_search and tools are enabled", func() {
		config := &state.AgentConfig{
			EnableKnowledgeBase: true,
			KBAutoSearch:        true,
			KBAsTools:           true,
		}
		result := state.ComputeKBStatus(config, true, "")
		Expect(result.AccessMode).To(Equal("both"))
	})

	It("falls back to auto_search when neither auto_search nor tools is set", func() {
		config := &state.AgentConfig{
			EnableKnowledgeBase: true,
			KBAutoSearch:        false,
			KBAsTools:           false,
		}
		result := state.ComputeKBStatus(config, true, "")
		Expect(result.AccessMode).To(Equal("auto_search"))
	})

	It("reports external_localrag from global URL when per-agent URL is empty", func() {
		config := &state.AgentConfig{
			EnableKnowledgeBase: true,
		}
		result := state.ComputeKBStatus(config, true, "http://global-rag:8080")
		Expect(result.ProviderType).To(Equal("external_localrag"))
	})

	It("uses explicit kb_results value when set", func() {
		config := &state.AgentConfig{
			EnableKnowledgeBase:  true,
			KnowledgeBaseResults: 10,
		}
		result := state.ComputeKBStatus(config, true, "")
		Expect(result.ResultLimit).To(Equal(10))
	})
})
