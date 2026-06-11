package localagi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// ActionDefinition represents the definition of an action
type ActionDefinition struct {
	Properties  map[string]interface{} `json:"properties"`
	Required    []string               `json:"required"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
}

// ActionResult represents the result of executing an action
type ActionResult struct {
	Job               interface{}            `json:"Job"`
	Result            string                 `json:"Result"`
	ImageBase64Result string                 `json:"ImageBase64Result"`
	Metadata          map[string]interface{} `json:"Metadata"`
}

// ListActions returns a list of all available actions
func (c *Client) ListActions() ([]string, error) {
	resp, err := c.doRequest(http.MethodGet, "/api/actions", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var actions []string
	if err := json.NewDecoder(resp.Body).Decode(&actions); err != nil {
		return nil, fmt.Errorf("error decoding response: %w", err)
	}

	return actions, nil
}

// GetActionDefinition retrieves the definition of a specific action
func (c *Client) GetActionDefinition(name string, config map[string]string) (*ActionDefinition, error) {
	path := fmt.Sprintf("/api/action/%s/definition", url.PathEscape(name))
	body := map[string]interface{}{"config": config}

	resp, err := c.doRequest(http.MethodPost, path, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var definition ActionDefinition
	if err := json.NewDecoder(resp.Body).Decode(&definition); err != nil {
		return nil, fmt.Errorf("error decoding response: %w", err)
	}

	return &definition, nil
}

// RunAction executes a specific action
func (c *Client) RunAction(name string, config map[string]string, params map[string]interface{}) (*ActionResult, error) {
	path := fmt.Sprintf("/api/action/%s/run", url.PathEscape(name))
	body := map[string]interface{}{
		"config": config,
		"params": params,
	}

	resp, err := c.doRequest(http.MethodPost, path, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result ActionResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("error decoding response: %w", err)
	}

	return &result, nil
}
