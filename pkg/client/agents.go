package localagi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// AgentConfig represents the configuration for an agent
type AgentConfig struct {
	Name            string   `json:"name"`
	Actions         []string `json:"actions,omitempty"`
	Connectors      []string `json:"connectors,omitempty"`
	PromptBlocks    []string `json:"prompt_blocks,omitempty"`
	InitialPrompt   string   `json:"initial_prompt,omitempty"`
	Parallel        bool     `json:"parallel,omitempty"`
	EnableReasoning bool     `json:"enable_reasoning,omitempty"`
}

// AgentStatus represents the status of an agent
type AgentStatus struct {
	Status string `json:"status"`
}

// ListAgents returns a list of all agents
func (c *Client) ListAgents() ([]string, error) {
	resp, err := c.doRequest(http.MethodGet, "/api/agents", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result struct {
		Agents []string `json:"agents"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("error decoding response: %w", err)
	}

	return result.Agents, nil
}

// GetAgentConfig retrieves the configuration for a specific agent
func (c *Client) GetAgentConfig(name string) (*AgentConfig, error) {
	path := fmt.Sprintf("/api/agent/%s/config", url.PathEscape(name))
	resp, err := c.doRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var config AgentConfig
	if err := json.NewDecoder(resp.Body).Decode(&config); err != nil {
		return nil, fmt.Errorf("error decoding response: %w", err)
	}

	return &config, nil
}

// CreateAgent creates a new agent with the given configuration
func (c *Client) CreateAgent(config *AgentConfig) error {
	resp, err := c.doRequest(http.MethodPost, "/api/agent/create", config)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var response map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return fmt.Errorf("error decoding response: %w", err)
	}

	if status, ok := response["status"]; ok && status == "ok" {
		return nil
	}
	return fmt.Errorf("failed to create agent: %v", response)
}

// UpdateAgentConfig updates the configuration for an existing agent
func (c *Client) UpdateAgentConfig(name string, config *AgentConfig) error {
	// Ensure the name in the URL matches the name in the config
	config.Name = name
	path := fmt.Sprintf("/api/agent/%s/config", url.PathEscape(name))

	resp, err := c.doRequest(http.MethodPut, path, config)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var response map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return fmt.Errorf("error decoding response: %w", err)
	}

	if status, ok := response["status"]; ok && status == "ok" {
		return nil
	}
	return fmt.Errorf("failed to update agent: %v", response)
}

// DeleteAgent removes an agent
func (c *Client) DeleteAgent(name string) error {
	path := fmt.Sprintf("/api/agent/%s", url.PathEscape(name))
	resp, err := c.doRequest(http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var response map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return fmt.Errorf("error decoding response: %w", err)
	}

	if status, ok := response["status"]; ok && status == "ok" {
		return nil
	}
	return fmt.Errorf("failed to delete agent: %v", response)
}

// PauseAgent pauses an agent
func (c *Client) PauseAgent(name string) error {
	path := fmt.Sprintf("/api/agent/%s/pause", url.PathEscape(name))
	resp, err := c.doRequest(http.MethodPut, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var response map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return fmt.Errorf("error decoding response: %w", err)
	}

	if status, ok := response["status"]; ok && status == "ok" {
		return nil
	}
	return fmt.Errorf("failed to pause agent: %v", response)
}

// StartAgent starts a paused agent
func (c *Client) StartAgent(name string) error {
	path := fmt.Sprintf("/api/agent/%s/start", url.PathEscape(name))
	resp, err := c.doRequest(http.MethodPut, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var response map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return fmt.Errorf("error decoding response: %w", err)
	}

	if status, ok := response["status"]; ok && status == "ok" {
		return nil
	}
	return fmt.Errorf("failed to start agent: %v", response)
}

// ExportAgent exports an agent configuration
func (c *Client) ExportAgent(name string) (*AgentConfig, error) {
	path := fmt.Sprintf("/settings/export/%s", url.PathEscape(name))
	resp, err := c.doRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var config AgentConfig
	if err := json.NewDecoder(resp.Body).Decode(&config); err != nil {
		return nil, fmt.Errorf("error decoding response: %w", err)
	}

	return &config, nil
}

// AgentInfo represents basic agent information
type AgentInfo struct {
	Active bool `json:"active"`
}

// GetAgent retrieves basic information about an agent
func (c *Client) GetAgent(name string) (*AgentInfo, error) {
	path := fmt.Sprintf("/api/agent/%s", url.PathEscape(name))
	resp, err := c.doRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var info AgentInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, fmt.Errorf("error decoding response: %w", err)
	}

	return &info, nil
}

// AgentStatusHistory represents the status history for an agent
type AgentStatusHistory struct {
	Name    string   `json:"Name"`
	History []string `json:"History"`
}

// GetAgentStatus retrieves the status history for an agent
func (c *Client) GetAgentStatus(name string) (*AgentStatusHistory, error) {
	path := fmt.Sprintf("/api/agent/%s/status", url.PathEscape(name))
	resp, err := c.doRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var status AgentStatusHistory
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		return nil, fmt.Errorf("error decoding response: %w", err)
	}

	return &status, nil
}

// Observable represents an observable event for an agent
type Observable struct {
	ID         int32       `json:"id"`
	ParentID   int32       `json:"parent_id,omitempty"`
	Agent      string      `json:"agent"`
	Name       string      `json:"name"`
	Icon       string      `json:"icon"`
	Creation   interface{} `json:"creation,omitempty"`
	Progress   interface{} `json:"progress,omitempty"`
	Completion interface{} `json:"completion,omitempty"`
}

// AgentObservables represents the observables for an agent
type AgentObservables struct {
	Name    string       `json:"Name"`
	History []Observable `json:"History"`
}

// GetAgentObservables retrieves the observables for an agent
func (c *Client) GetAgentObservables(name string) (*AgentObservables, error) {
	path := fmt.Sprintf("/api/agent/%s/observables", url.PathEscape(name))
	resp, err := c.doRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var observables AgentObservables
	if err := json.NewDecoder(resp.Body).Decode(&observables); err != nil {
		return nil, fmt.Errorf("error decoding response: %w", err)
	}

	return &observables, nil
}

// ClearAgentObservables clears the observables history for an agent
func (c *Client) ClearAgentObservables(name string) error {
	path := fmt.Sprintf("/api/agent/%s/observables", url.PathEscape(name))
	resp, err := c.doRequest(http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return nil
}

// AgentConfigMeta represents the metadata for agent configuration
type AgentConfigMeta struct {
	Filters        interface{} `json:"filters"`
	Fields         interface{} `json:"fields"`
	Connectors     interface{} `json:"connectors"`
	Actions        interface{} `json:"actions"`
	DynamicPrompts interface{} `json:"dynamicPrompts"`
	MCPServers     interface{} `json:"mcpServers"`
}

// GetAgentConfigMeta retrieves the agent configuration metadata
func (c *Client) GetAgentConfigMeta() (*AgentConfigMeta, error) {
	resp, err := c.doRequest(http.MethodGet, "/api/agent/config/metadata", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var meta AgentConfigMeta
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		return nil, fmt.Errorf("error decoding response: %w", err)
	}

	return &meta, nil
}

// ImportAgent imports an agent configuration
func (c *Client) ImportAgent(config *AgentConfig) error {
	resp, err := c.doRequest(http.MethodPost, "/settings/import", config)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var response map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return fmt.Errorf("error decoding response: %w", err)
	}

	if status, ok := response["status"]; ok && status == "ok" {
		return nil
	}
	return fmt.Errorf("failed to import agent: %v", response)
}

// AgentRole represents a role in an agent group
type AgentRole struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	SystemPrompt string `json:"system_prompt"`
}

// GenerateGroupProfiles generates profiles for an agent group
func (c *Client) GenerateGroupProfiles(description string) ([]AgentRole, error) {
	body := map[string]string{"description": description}
	resp, err := c.doRequest(http.MethodPost, "/api/agent/group/generateProfiles", body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var roles []AgentRole
	if err := json.NewDecoder(resp.Body).Decode(&roles); err != nil {
		return nil, fmt.Errorf("error decoding response: %w", err)
	}

	return roles, nil
}

// CreateGroup creates a group of agents
func (c *Client) CreateGroup(agents []AgentRole, config *AgentConfig) error {
	body := map[string]interface{}{
		"agents":       agents,
		"agent_config": config,
	}
	resp, err := c.doRequest(http.MethodPost, "/api/agent/group/create", body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var response map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return fmt.Errorf("error decoding response: %w", err)
	}

	if status, ok := response["status"]; ok && status == "ok" {
		return nil
	}
	return fmt.Errorf("failed to create group: %v", response)
}
