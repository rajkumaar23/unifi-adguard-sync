package unifi

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"
)

// Client talks to a UniFi OS controller (UDR, UDM, UDM-Pro, etc.).
type Client struct {
	baseURL    string
	site       string
	http       *http.Client
	csrfToken  string
}

type loginRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	Token      string `json:"token,omitempty"`
	RememberMe bool   `json:"rememberMe"`
}

// Device represents a client entry from the UniFi network application.
type Device struct {
	MAC      string `json:"mac"`
	Name     string `json:"name"`     // user-set alias
	Hostname string `json:"hostname"` // DHCP hostname
	IP       string `json:"ip"`       // current IP (populated for active clients)
}

// DisplayName returns the best available human-readable name for the device.
func (d *Device) DisplayName() string {
	if d.Name != "" {
		return d.Name
	}
	return d.Hostname
}

type apiResponse struct {
	Data []Device `json:"data"`
	Meta struct {
		RC string `json:"rc"`
	} `json:"meta"`
}

// New creates a new UniFi client. TLS verification is disabled because
// self-signed certificates are common on local controllers.
func New(baseURL, site string) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
	}

	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		site:    site,
		http: &http.Client{
			Jar:       jar,
			Timeout:   30 * time.Second,
			Transport: transport,
		},
	}, nil
}

// Login authenticates with the UniFi OS controller.
// If totpSecret is non-empty a TOTP code is generated automatically.
func (c *Client) Login(username, password, totpSecret string) error {
	req := loginRequest{
		Username:   username,
		Password:   password,
		RememberMe: false,
	}

	if totpSecret != "" {
		code, err := totp.GenerateCode(strings.ToUpper(strings.ReplaceAll(totpSecret, " ", "")), time.Now())
		if err != nil {
			return fmt.Errorf("generating TOTP code: %w", err)
		}
		req.Token = code
	}

	body, err := json.Marshal(req)
	if err != nil {
		return err
	}

	resp, err := c.http.Post(c.baseURL+"/api/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("login request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("login failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	// UniFi OS returns the CSRF token in the response header; capture it so
	// we can include it on subsequent state-changing requests if needed.
	if csrf := resp.Header.Get("X-CSRF-Token"); csrf != "" {
		c.csrfToken = csrf
	}

	return nil
}

// GetClients returns currently active clients from the UniFi controller,
// matching what the UI shows. Clients with no usable name are excluded.
func (c *Client) GetClients() ([]Device, error) {
	// stat/sta returns active/connected clients with populated IPs.
	// rest/user returns all historical clients but IPs are often missing.
	url := fmt.Sprintf("%s/proxy/network/api/s/%s/stat/sta", c.baseURL, c.site)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	if c.csrfToken != "" {
		req.Header.Set("X-CSRF-Token", c.csrfToken)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("getting clients: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("get clients failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var result apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}

	// Drop clients that have no name and no hostname — nothing useful to sync.
	var devices []Device
	for _, d := range result.Data {
		if d.MAC != "" && d.DisplayName() != "" {
			devices = append(devices, d)
		}
	}
	return devices, nil
}
