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
	retry      int           // max additional attempts after the first
	retryWait  time.Duration // wait between retries

	// Incremental sync state for GetServerState.
	lastRid           int          // last response ID from /sync/maindata
	cachedServerState *ServerState // cached result when no changes since lastRid
}

// NewClient creates a new qBittorrent API client.
func NewClient(baseURL, username, password string, bypassAuth bool, timeout time.Duration, retry int) *Client {
	baseURL = strings.TrimRight(baseURL, "/")
	if retry < 0 {
		retry = 0
	}
	return &Client{
		baseURL:    baseURL,
		username:   username,
		password:   password,
		bypassAuth: bypassAuth,
		httpClient: &http.Client{
			Timeout: timeout,
		},
		retry:     retry,
		retryWait: 1 * time.Second,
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

// doWithRetry is like do but retries up to c.retry additional times on
// transient failures: network errors and HTTP 5xx status codes.
// A single HTTP 403 (expired/missing SID, e.g. after a qBittorrent restart)
// triggers one re-login before retrying; any other client error (4xx) is
// returned immediately since retrying won't help.
// bodyStr is the pre-encoded form body (empty for GET requests); it is
// accepted as a string so a fresh io.Reader can be created on each retry.
func (c *Client) doWithRetry(method, path, bodyStr, contentType string) (*http.Response, error) {
	var lastErr error
	reLoggedIn := false

	for attempt := 0; attempt <= c.retry; attempt++ {
		if attempt > 0 {
			time.Sleep(c.retryWait)
		}

		var body io.Reader
		if bodyStr != "" {
			body = strings.NewReader(bodyStr)
		}

		resp, err := c.do(method, path, body, contentType)
		if err != nil {
			lastErr = err
			continue
		}

		// qBittorrent returns 403 when the SID cookie is missing or stale
		// (e.g. after a qBittorrent restart invalidates the session). Re-login
		// once and retry with the fresh session instead of failing permanently.
		if resp.StatusCode == http.StatusForbidden && !c.bypassAuth && !reLoggedIn {
			resp.Body.Close()
			reLoggedIn = true
			c.sid = ""
			if err := c.Login(); err != nil {
				return nil, fmt.Errorf("re-login after HTTP 403: %w", err)
			}
			lastErr = fmt.Errorf("session expired (HTTP 403)")
			continue
		}

		// Don't retry client errors (4xx) — retrying won't help.
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return resp, nil
		}

		// Server error (5xx) — retry.
		if resp.StatusCode >= 500 {
			resp.Body.Close()
			lastErr = fmt.Errorf("server error (HTTP %d)", resp.StatusCode)
			continue
		}

		return resp, nil
	}

	return nil, fmt.Errorf("after %d retries: %w", c.retry, lastErr)
}

// GetTorrents fetches all torrents matching the filter.
// filter can be: all, downloading, seeding, completed, paused, active, inactive, errored
func (c *Client) GetTorrents(filter string) ([]Torrent, error) {
	path := "/api/v2/torrents/info"
	if filter != "" {
		path += "?filter=" + url.QueryEscape(filter)
	}

	resp, err := c.doWithRetry("GET", path, "", "")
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
// Uses the /sync/maindata rid parameter for incremental sync: after the first
// call (which returns full data), subsequent calls pass the last known rid and
// receive only changed fields, dramatically reducing response size.
func (c *Client) GetServerState() (*ServerState, error) {
	path := fmt.Sprintf("/api/v2/sync/maindata?rid=%d", c.lastRid)

	resp, err := c.doWithRetry("GET", path, "", "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("get server state failed (HTTP %d): %s", resp.StatusCode, string(body))
	}

	var maindata struct {
		RID         int          `json:"rid"`
		FullUpdate  bool         `json:"full_update"`
		ServerState *ServerState `json:"server_state"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&maindata); err != nil {
		return nil, fmt.Errorf("decoding server state: %w", err)
	}

	c.lastRid = maindata.RID

	// If server_state was present in the response, update the cache.
	if maindata.ServerState != nil {
		c.cachedServerState = maindata.ServerState
	}

	// Return cached state (updated from this response, or from a previous call).
	if c.cachedServerState == nil {
		return nil, fmt.Errorf("no server state available yet")
	}
	return c.cachedServerState, nil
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

	bodyStr := data.Encode()
	resp, err := c.doWithRetry("POST", "/api/v2/torrents/delete", bodyStr, "application/x-www-form-urlencoded")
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

	bodyStr := data.Encode()
	resp, err := c.doWithRetry("POST", "/api/v2/torrents/pause", bodyStr, "application/x-www-form-urlencoded")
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

	bodyStr := data.Encode()
	resp, err := c.doWithRetry("POST", "/api/v2/torrents/resume", bodyStr, "application/x-www-form-urlencoded")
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

	bodyStr := data.Encode()
	resp, err := c.doWithRetry("POST", "/api/v2/torrents/addTags", bodyStr, "application/x-www-form-urlencoded")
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
