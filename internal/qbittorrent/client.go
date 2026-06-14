package qbittorrent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client provides access to the qBittorrent WebUI API.
type Client struct {
	baseURL    string
	username   string
	password   string
	bypassAuth bool
	httpClient *http.Client
	sid        string
}

// NewClient creates a new qBittorrent API client.
func NewClient(baseURL, username, password string, bypassAuth bool, timeout time.Duration, retry int) *Client {
	baseURL = strings.TrimRight(baseURL, "/")
	return &Client{
		baseURL:    baseURL,
		username:   username,
		password:   password,
		bypassAuth: bypassAuth,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

// Login authenticates with qBittorrent and stores the SID cookie.
// If bypassAuth is true (qBittorrent has "bypass authentication" enabled),
// Login is a no-op and all requests will be sent without an SID cookie.
func (c *Client) Login() error {
	if c.bypassAuth {
		return nil
	}

	data := url.Values{}
	data.Set("username", c.username)
	data.Set("password", c.password)

	req, err := http.NewRequest("POST", c.baseURL+"/api/v2/auth/login", strings.NewReader(data.Encode()))
	if err != nil {
		return fmt.Errorf("creating login request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", c.baseURL)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("login request: %w", err)
	}
	defer resp.Body.Close()

	// qBittorrent returns 200 with Set-Cookie on normal auth,
	// or 204 (No Content) when bypass-auth is enabled on the server side.
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("login failed (HTTP %d): %s", resp.StatusCode, string(body))
	}

	// Extract SID from Set-Cookie header
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "SID" {
			c.sid = cookie.Value
			return nil
		}
	}

	// No SID cookie — qBittorrent likely has bypass-auth enabled.
	// Proceed without session; API requests will work unauthenticated.
	return nil
}

// IsLoggedIn checks whether we have a valid session.
func (c *Client) IsLoggedIn() bool {
	return c.sid != ""
}

// do performs an authenticated HTTP request.
func (c *Client) do(method, path string, body io.Reader, contentType string) (*http.Response, error) {
	req, err := http.NewRequest(method, c.baseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Referer", c.baseURL)
	if c.sid != "" {
		req.AddCookie(&http.Cookie{Name: "SID", Value: c.sid})
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sending request: %w", err)
	}
	return resp, nil
}

// GetTorrents fetches all torrents matching the filter.
// filter can be: all, downloading, seeding, completed, paused, active, inactive, errored
func (c *Client) GetTorrents(filter string) ([]Torrent, error) {
	path := "/api/v2/torrents/info"
	if filter != "" {
		path += "?filter=" + url.QueryEscape(filter)
	}

	resp, err := c.do("GET", path, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("get torrents failed (HTTP %d): %s", resp.StatusCode, string(body))
	}

	var torrents []Torrent
	if err := json.NewDecoder(resp.Body).Decode(&torrents); err != nil {
		return nil, fmt.Errorf("decoding torrents: %w", err)
	}
	return torrents, nil
}

// GetServerState fetches global server state including free disk space.
func (c *Client) GetServerState() (*ServerState, error) {
	resp, err := c.do("GET", "/api/v2/sync/maindata", nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("get server state failed (HTTP %d): %s", resp.StatusCode, string(body))
	}

	var maindata struct {
		ServerState ServerState `json:"server_state"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&maindata); err != nil {
		return nil, fmt.Errorf("decoding server state: %w", err)
	}
	return &maindata.ServerState, nil
}

// DeleteTorrents removes torrents by hash.
// deleteFiles determines whether to also delete the downloaded data.
func (c *Client) DeleteTorrents(hashes []string, deleteFiles bool) error {
	if len(hashes) == 0 {
		return nil
	}
	data := url.Values{}
	data.Set("hashes", strings.Join(hashes, "|"))
	if deleteFiles {
		data.Set("deleteFiles", "true")
	} else {
		data.Set("deleteFiles", "false")
	}

	resp, err := c.do("POST", "/api/v2/torrents/delete", strings.NewReader(data.Encode()), "application/x-www-form-urlencoded")
	if err != nil {
		return fmt.Errorf("delete request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("delete torrents failed (HTTP %d): %s", resp.StatusCode, string(body))
	}
	return nil
}

// PauseTorrents pauses torrents by hash.
func (c *Client) PauseTorrents(hashes []string) error {
	if len(hashes) == 0 {
		return nil
	}
	data := url.Values{}
	data.Set("hashes", strings.Join(hashes, "|"))

	resp, err := c.do("POST", "/api/v2/torrents/pause", strings.NewReader(data.Encode()), "application/x-www-form-urlencoded")
	if err != nil {
		return fmt.Errorf("pause request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("pause torrents failed (HTTP %d): %s", resp.StatusCode, string(body))
	}
	return nil
}

// ResumeTorrents resumes torrents by hash.
func (c *Client) ResumeTorrents(hashes []string) error {
	if len(hashes) == 0 {
		return nil
	}
	data := url.Values{}
	data.Set("hashes", strings.Join(hashes, "|"))

	resp, err := c.do("POST", "/api/v2/torrents/resume", strings.NewReader(data.Encode()), "application/x-www-form-urlencoded")
	if err != nil {
		return fmt.Errorf("resume request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("resume torrents failed (HTTP %d): %s", resp.StatusCode, string(body))
	}
	return nil
}

// AddTags adds tags to torrents.
func (c *Client) AddTags(hashes []string, tags string) error {
	if len(hashes) == 0 {
		return nil
	}
	data := url.Values{}
	data.Set("hashes", strings.Join(hashes, "|"))
	data.Set("tags", tags)

	resp, err := c.do("POST", "/api/v2/torrents/addTags", strings.NewReader(data.Encode()), "application/x-www-form-urlencoded")
	if err != nil {
		return fmt.Errorf("add tags request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("add tags failed (HTTP %d): %s", resp.StatusCode, string(body))
	}
	return nil
}
