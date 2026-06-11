package services

import (
	"encoding/json"
	"testing"

	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/LocalAGI/services/filters"
)

// ---------- helpers ----------

func regexConfig(name, pattern string, allowOnMatch, isTrigger bool) state.FiltersConfig {
	cfg := filters.RegexFilterConfig{
		Name:         name,
		Pattern:      pattern,
		AllowOnMatch: allowOnMatch,
		IsTrigger:    isTrigger,
	}
	b, _ := json.Marshal(cfg)
	return state.FiltersConfig{Type: filters.FilterRegex, Config: string(b)}
}

func classifierConfig(name, description, model, apiURL string, allowOnMatch, isTrigger bool) state.FiltersConfig {
	cfg := filters.ClassifierFilterConfig{
		Name:         name,
		Description:  description,
		Model:        model,
		APIURL:       apiURL,
		AllowOnMatch: allowOnMatch,
		IsTrigger:    isTrigger,
	}
	b, _ := json.Marshal(cfg)
	return state.FiltersConfig{Type: filters.FilterClassifier, Config: string(b)}
}

func agentWithFilters(fs ...state.FiltersConfig) *state.AgentConfig {
	return &state.AgentConfig{
		Name:    "test-agent",
		Model:   "gpt-4",
		APIURL:  "http://localhost:11434",
		APIKey:  "test-key",
		Filters: fs,
	}
}

// ---------- regex tests ----------

func TestDryRunFilters_RegexAllowOnMatch_Passes(t *testing.T) {
	// allow_on_match=true + pattern matches → pass=true
	agent := agentWithFilters(
		regexConfig("spam-filter", `(?i)buy now`, true, false),
	)
	results := DryRunFilters(agent, "Buy Now! Limited offer")

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	r := results[0]
	if r.FilterType != filters.FilterRegex {
		t.Errorf("expected filter_type=%q, got %q", filters.FilterRegex, r.FilterType)
	}
	if r.FilterName != "spam-filter" {
		t.Errorf("expected filter_name=%q, got %q", "spam-filter", r.FilterName)
	}
	if !r.Evaluated {
		t.Error("expected evaluated=true")
	}
	if !r.Matched {
		t.Error("expected matched=true (pattern should match)")
	}
	if !r.Pass {
		t.Errorf("expected pass=true (allow_on_match=true, matched=true)")
	}
	if r.Error != "" {
		t.Errorf("expected no error, got %q", r.Error)
	}
}

func TestDryRunFilters_RegexAllowOnMatch_Blocks(t *testing.T) {
	// allow_on_match=true + pattern does NOT match → pass=false
	agent := agentWithFilters(
		regexConfig("spam-filter", `(?i)buy now`, true, false),
	)
	results := DryRunFilters(agent, "Hello, how are you?")

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	r := results[0]
	if r.Matched {
		t.Error("expected matched=false")
	}
	if r.Pass {
		t.Error("expected pass=false (allow_on_match=true, matched=false)")
	}
}

func TestDryRunFilters_RegexBlockOnMatch(t *testing.T) {
	// allow_on_match=false + pattern matches → pass=false (block)
	agent := agentWithFilters(
		regexConfig("profanity", `(?i)badword`, false, false),
	)
	results := DryRunFilters(agent, "this contains badword here")

	r := results[0]
	if !r.Matched {
		t.Error("expected matched=true")
	}
	if r.Pass {
		t.Error("expected pass=false (allow_on_match=false, matched=true)")
	}
}

func TestDryRunFilters_RegexTrigger(t *testing.T) {
	// is_trigger=true filter
	agent := agentWithFilters(
		regexConfig("support-trigger", `(?i)help|support`, true, true),
	)
	results := DryRunFilters(agent, "I need help with my account")

	r := results[0]
	if !r.IsTrigger {
		t.Error("expected is_trigger=true")
	}
	if !r.Pass {
		t.Error("expected pass=true")
	}
}

// ---------- invalid config tests ----------

func TestDryRunFilters_InvalidRegex(t *testing.T) {
	// Broken regex pattern should produce an error result
	agent := agentWithFilters(
		regexConfig("broken", `[invalid`, true, false),
	)
	results := DryRunFilters(agent, "anything")

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	r := results[0]
	if r.Error == "" {
		t.Error("expected non-empty error for invalid regex")
	}
	if r.Evaluated {
		t.Error("expected evaluated=false when construction fails")
	}
	if r.Pass {
		t.Error("expected pass=false for broken filter")
	}
}

func TestDryRunFilters_InvalidJSON(t *testing.T) {
	// Completely broken JSON config
	agent := agentWithFilters(state.FiltersConfig{
		Type:   filters.FilterRegex,
		Config: `{not valid json`,
	})
	results := DryRunFilters(agent, "hello")

	r := results[0]
	if r.Error == "" {
		t.Error("expected error for invalid JSON config")
	}
	if r.Evaluated {
		t.Error("expected evaluated=false")
	}
}

func TestDryRunFilters_ClassifierMissingName(t *testing.T) {
	// Classifier with empty name should fail construction
	agent := agentWithFilters(
		classifierConfig("", "some description", "", "", true, false),
	)
	results := DryRunFilters(agent, "hello")

	r := results[0]
	if r.FilterType != filters.FilterClassifier {
		t.Errorf("expected filter_type=%q, got %q", filters.FilterClassifier, r.FilterType)
	}
	if r.Error == "" {
		t.Error("expected error for classifier with no name")
	}
	if r.Evaluated {
		t.Error("expected evaluated=false")
	}
}

func TestDryRunFilters_ClassifierMissingDescription(t *testing.T) {
	// Classifier with empty description should fail construction
	agent := agentWithFilters(
		classifierConfig("my-classifier", "", "", "", true, false),
	)
	results := DryRunFilters(agent, "hello")

	r := results[0]
	if r.Error == "" {
		t.Error("expected error for classifier with no description")
	}
}

// ---------- unknown filter type ----------

func TestDryRunFilters_UnknownFilterType(t *testing.T) {
	agent := agentWithFilters(state.FiltersConfig{
		Type:   "sentiment",
		Config: `{"name":"sentiment-filter"}`,
	})
	results := DryRunFilters(agent, "I am happy")

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	r := results[0]
	if r.FilterType != "sentiment" {
		t.Errorf("expected filter_type=%q, got %q", "sentiment", r.FilterType)
	}
	if r.Error == "" {
		t.Error("expected error for unknown filter type")
	}
	if r.Pass {
		t.Error("expected pass=false for unknown filter")
	}
	if r.Evaluated {
		t.Error("expected evaluated=false for unknown filter")
	}
}

// ---------- classifier dependency unavailable ----------

func TestDryRunFilters_ClassifierValidButNotEvaluated(t *testing.T) {
	// A valid classifier filter should be constructed successfully but NOT
	// evaluated (Apply not called) because it would hit an external LLM.
	agent := agentWithFilters(
		classifierConfig("tech-support", "technical support request", "gpt-4", "http://unreachable:9999", true, false),
	)
	results := DryRunFilters(agent, "My printer is broken")

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	r := results[0]
	if r.FilterType != filters.FilterClassifier {
		t.Errorf("expected filter_type=%q, got %q", filters.FilterClassifier, r.FilterType)
	}
	if r.FilterName != "tech-support" {
		t.Errorf("expected filter_name=%q, got %q", "tech-support", r.FilterName)
	}
	if r.Evaluated {
		t.Error("classifier must NOT be evaluated in dry-run (external LLM dependency)")
	}
	// Error field signals the skip reason
	if r.Error == "" {
		t.Error("expected non-empty error explaining the LLM skip")
	}
}

// ---------- mixed filters ----------

func TestDryRunFilters_MixedFilters(t *testing.T) {
	agent := agentWithFilters(
		regexConfig("allow-all", `.*`, true, false),
		state.FiltersConfig{Type: "unknown-type", Config: `{}`},
		classifierConfig("intent", "customer intent", "", "", true, true),
		regexConfig("broken", `[bad`, false, false),
	)
	results := DryRunFilters(agent, "test message")

	if len(results) != 4 {
		t.Fatalf("expected 4 results, got %d", len(results))
	}

	// 1) regex "allow-all" → pass
	if !results[0].Pass || !results[0].Evaluated {
		t.Errorf("result[0]: expected pass+evaluated, got %+v", results[0])
	}
	// 2) unknown → error
	if results[1].Error == "" {
		t.Errorf("result[1]: expected error for unknown type")
	}
	// 3) classifier → valid but not evaluated
	if results[2].Evaluated {
		t.Error("result[2]: classifier must not be evaluated")
	}
	if results[2].Error == "" {
		t.Error("result[2]: classifier should report skip reason")
	}
	// 4) broken regex → error
	if results[3].Error == "" {
		t.Error("result[3]: expected error for broken regex")
	}
}

func TestDryRunFilters_NoFilters(t *testing.T) {
	agent := agentWithFilters()
	results := DryRunFilters(agent, "hello")

	if len(results) != 0 {
		t.Errorf("expected 0 results for agent with no filters, got %d", len(results))
	}
}

// ---------- overall verdict semantics ----------
// These tests validate the semantics that the HTTP handler uses for
// overall_pass: every non-trigger must pass AND, if any triggers exist,
// at least one trigger must pass.

func TestDryRunFilters_Verdict_AllPass(t *testing.T) {
	// Two allow-all regex non-triggers → both pass
	agent := agentWithFilters(
		regexConfig("a", `.*`, true, false),
		regexConfig("b", `.*`, true, false),
	)
	results := DryRunFilters(agent, "msg")
	if len(results) != 2 {
		t.Fatal("expected 2 results")
	}
	for _, r := range results {
		if !r.Pass {
			t.Errorf("expected all to pass")
		}
	}
}
