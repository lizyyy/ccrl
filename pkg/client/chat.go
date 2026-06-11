package localagi

import (
	"fmt"
	"net/http"
	"net/url"
)

// Message represents a chat message
type Message struct {
	Message string `json:"message"`
}

// ChatResponse represents a response from the agent
type ChatResponse struct {
	Response string `json:"response"`
}

// SendMessage sends a message to an agent
func (c *Client) SendMessage(agentName, message string) error {
	path := fmt.Sprintf("/api/chat/%s", url.PathEscape(agentName))

	msg := Message{
		Message: message,
	}

	resp, err := c.doRequest(http.MethodPost, path, msg)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return nil
}

// Notify sends a notification to an agent
func (c *Client) Notify(agentName, message string) error {
	path := fmt.Sprintf("/api/notify/%s", url.PathEscape(agentName))

	msg := Message{
		Message: message,
	}

	resp, err := c.doRequest(http.MethodGet, path, msg)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return nil
}
