package services

import (
	"fmt"

	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/LocalAGI/core/types"
	"github.com/mudler/LocalAGI/pkg/config"
	"github.com/mudler/LocalAGI/services/filters"
	"github.com/mudler/xlog"
)

// FilterDryRunResult describes the outcome of running a single filter against a
// sample message. It is used exclusively by the dry-run debug endpoint and never
// triggers connectors, agent jobs, or external sends.
type FilterDryRunResult struct {
	FilterType string `json:"filter_type"`           // "regex", "classifier", or the raw type string
	FilterName string `json:"filter_name,omitempty"` // name from filter config (empty if config is broken)
	Pass       bool   `json:"pass"`                  // whether the filter would let the message through
	IsTrigger  bool   `json:"is_trigger"`            // whether this filter is configured as a trigger
	Matched    bool   `json:"matched"`               // raw match result before allow_on_match inversion
	Evaluated  bool   `json:"evaluated"`             // true when Apply() was actually executed
	Reason     string `json:"reason"`                // human-readable explanation
	Error      string `json:"error,omitempty"`       // non-empty when the filter could not be constructed or evaluated
}

// DryRunFilters inspects every FiltersConfig entry declared on agentConfig and
// reports what each filter would do with sampleMessage. Regex filters are fully
// evaluated (they are pure). Classifier filters are only validated — their Apply
// method is never called because it would trigger an external LLM request.
func DryRunFilters(agentConfig *state.AgentConfig, sampleMessage string) []FilterDryRunResult {
	results := make([]FilterDryRunResult, 0, len(agentConfig.Filters))

	// Build the synthetic job the same way extractInputFromJob would read it.
	job := &types.Job{
		Metadata: map[string]interface{}{
			"input": sampleMessage,
		},
	}

	for _, f := range agentConfig.Filters {
		switch f.Type {
		case filters.FilterRegex:
			rf, err := filters.NewRegexFilter(f.Config)
			if err != nil {
				results = append(results, FilterDryRunResult{
					FilterType: filters.FilterRegex,
					Pass:       false,
					Evaluated:  false,
					Reason:     "filter could not be constructed",
					Error:      err.Error(),
				})
				continue
			}
			pass, applyErr := rf.Apply(job)
			if applyErr != nil {
				results = append(results, FilterDryRunResult{
					FilterType: filters.FilterRegex,
					FilterName: rf.Name(),
					Pass:       false,
					IsTrigger:  rf.IsTrigger(),
					Evaluated:  false,
					Reason:     "filter returned an error during evaluation",
					Error:      applyErr.Error(),
				})
				continue
			}
			// Determine the raw regex match so the caller can see the logic.
			matched := rf.MatchString(sampleMessage)
			reason := fmt.Sprintf("regex %q (pattern=%q) — matched=%v, allow_on_match=%v → pass=%v",
				rf.Name(), rf.Pattern(), matched, rf.AllowOnMatch(), pass)
			results = append(results, FilterDryRunResult{
				FilterType: filters.FilterRegex,
				FilterName: rf.Name(),
				Pass:       pass,
				IsTrigger:  rf.IsTrigger(),
				Matched:    matched,
				Evaluated:  true,
				Reason:     reason,
			})

		case filters.FilterClassifier:
			// Only validate construction; never call Apply() — it would hit an
			// external LLM endpoint.
			cf, err := filters.NewClassifierFilter(f.Config, agentConfig)
			if err != nil {
				results = append(results, FilterDryRunResult{
					FilterType: filters.FilterClassifier,
					Pass:       false,
					Evaluated:  false,
					Reason:     "filter could not be constructed",
					Error:      err.Error(),
				})
				continue
			}
			results = append(results, FilterDryRunResult{
				FilterType: filters.FilterClassifier,
				FilterName: cf.Name(),
				Pass:       false,
				IsTrigger:  cf.IsTrigger(),
				Evaluated:  false,
				Reason:     "classifier filter is valid but requires an external LLM call; skipped in dry-run",
				Error:      "classifier evaluation skipped (external dependency)",
			})

		default:
			results = append(results, FilterDryRunResult{
				FilterType: f.Type,
				Pass:       false,
				Evaluated:  false,
				Reason:     "unknown filter type",
				Error:      fmt.Sprintf("unrecognized filter type %q", f.Type),
			})
		}
	}

	return results
}

func Filters(a *state.AgentConfig) types.JobFilters {
	var result []types.JobFilter
	for _, f := range a.Filters {
		var filter types.JobFilter
		var err error
		switch f.Type {
		case filters.FilterRegex:
			filter, err = filters.NewRegexFilter(f.Config)
			if err != nil {
				xlog.Error("Failed to configure regex", "err", err.Error())
				continue
			}
		case filters.FilterClassifier:
			filter, err = filters.NewClassifierFilter(f.Config, a)
			if err != nil {
				xlog.Error("failed to configure classifier", "err", err.Error())
				continue
			}
		default:
			xlog.Error("Unrecognized filter type", "type", f.Type)
			continue
		}
		result = append(result, filter)
	}
	return result
}

// FiltersConfigMeta returns all filter config metas for UI.
func FiltersConfigMeta() []config.FieldGroup {
	return []config.FieldGroup{
		filters.RegexFilterConfigMeta(),
		filters.ClassifierFilterConfigMeta(),
	}
}
