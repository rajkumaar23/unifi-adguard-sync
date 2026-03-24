package adguard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"
)

// Client talks to an AdGuard Home instance.
type Client struct {
	baseURL string
	http    *http.Client
}

type loginRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

// ClientEntry mirrors the AdGuard Home client object.
type ClientEntry struct {
	Name                    string   `json:"name"`
	IDs                     []string `json:"ids"`
	Tags                    []string `json:"tags"`
	UseGlobalSettings       bool     `json:"use_global_settings"`
	UseGlobalBlockedServices bool    `json:"use_global_blocked_services"`
}

type clientsResponse struct {
	Clients     []ClientEntry `json:"clients"`
	AutoClients []ClientEntry `json:"auto_clients"`
}

type updateRequest struct {
	Name string      `json:"name"`
	Data ClientEntry `json:"data"`
}

type deleteRequest struct {
	Name string `json:"name"`
}

// APIError carries a non-2xx response from AdGuard Home.
type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("AdGuard API error (HTTP %d): %s", e.StatusCode, e.Body)
}

// IsDuplicate reports whether the error is a known duplicate-entry error.
func (e *APIError) IsDuplicate() bool {
	lower := strings.ToLower(e.Body)
	return strings.Contains(lower, "client already exists") ||
		strings.Contains(lower, "another client uses the same id")
}

// New creates an AdGuard Home client.
func New(baseURL string) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}

	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http: &http.Client{
			Jar:     jar,
			Timeout: 30 * time.Second,
		},
	}, nil
}

// Login authenticates and stores the session cookie for subsequent calls.
func (c *Client) Login(username, password string) error {
	body, err := json.Marshal(loginRequest{Name: username, Password: password})
	if err != nil {
		return err
	}

	resp, err := c.http.Post(c.baseURL+"/control/login", "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("login request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("login failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	return nil
}

// GetClients returns all manually configured AdGuard Home clients.
func (c *Client) GetClients() ([]ClientEntry, error) {
	resp, err := c.http.Get(c.baseURL + "/control/clients")
	if err != nil {
		return nil, fmt.Errorf("getting clients: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("get clients failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var result clientsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	return result.Clients, nil
}

// AddClient creates a new client entry in AdGuard Home.
func (c *Client) AddClient(entry ClientEntry) error {
	return c.post("/control/clients/add", entry)
}

// UpdateClient replaces the client identified by oldName with the new entry.
func (c *Client) UpdateClient(oldName string, entry ClientEntry) error {
	return c.post("/control/clients/update", updateRequest{Name: oldName, Data: entry})
}

// DeleteClient removes the client with the given name from AdGuard Home.
func (c *Client) DeleteClient(name string) error {
	return c.post("/control/clients/delete", deleteRequest{Name: name})
}

func (c *Client) post(path string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	resp, err := c.http.Post(c.baseURL+path, "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("POST %s: %w", path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		return &APIError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(raw))}
	}

	return nil
}
