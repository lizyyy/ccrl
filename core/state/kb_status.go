package state

// KBStatusResponse describes the effective knowledge base state for an agent.
// API keys are intentionally excluded from this struct.
type KBStatusResponse struct {
	Enabled           bool   `json:"enabled"`
	Active            bool   `json:"active"`
	ProviderType      string `json:"provider_type,omitempty"`
	AccessMode        string `json:"access_mode,omitempty"`
	ResultLimit       int    `json:"result_limit"`
	UnavailableReason string `json:"unavailable_reason,omitempty"`
}

// ComputeKBStatus derives the effective KB state from an agent's config,
// the pool-level RAG provider availability, and the global LocalRAG URL.
// It mirrors the wiring logic in AgentPool.startAgentWithConfig without
// restarting the agent or touching any runtime state.
func ComputeKBStatus(config *AgentConfig, hasRAGProvider bool, globalLocalRAGURL string) KBStatusResponse {
	if !config.EnableKnowledgeBase {
		return KBStatusResponse{}
	}

	resp := KBStatusResponse{
		Enabled: true,
		Active:  hasRAGProvider,
	}

	if !hasRAGProvider {
		resp.UnavailableReason = "no RAG provider configured"
		return resp
	}

	// Provider type: per-agent LocalRAGURL takes precedence, then global.
	if config.LocalRAGURL != "" || globalLocalRAGURL != "" {
		resp.ProviderType = "external_localrag"
	} else {
		resp.ProviderType = "built_in_collections"
	}

	// Access mode: mirrors pool.go fallback — if neither auto_search nor
	// as_tools is set, auto_search is forced on.
	switch {
	case config.KBAutoSearch && config.KBAsTools:
		resp.AccessMode = "both"
	case config.KBAsTools:
		resp.AccessMode = "tools"
	default:
		resp.AccessMode = "auto_search"
	}

	// Result limit: mirrors pool.go default of 5.
	if config.KnowledgeBaseResults > 0 {
		resp.ResultLimit = config.KnowledgeBaseResults
	} else {
		resp.ResultLimit = 5
	}

	return resp
}
