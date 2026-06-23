package notify

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cookog/seedprune/internal/engine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNotifierHTTPClientTimeout(t *testing.T) {
	c := notifierHTTPClient()
	assert.Equal(t, 30*time.Second, c.Timeout,
		"notifier HTTP client should have a 30s timeout to prevent hanging")
}

func TestDiscordNotifier_HasTimeoutClient(t *testing.T) {
	d := NewDiscordNotifier("http://example.com")
	c, ok := d.httpClient.(*http.Client)
	require.True(t, ok, "httpClient should be an *http.Client")
	assert.Equal(t, 30*time.Second, c.Timeout)
}

func TestGotifyNotifier_HasTimeoutClient(t *testing.T) {
	g := NewGotifyNotifier("http://example.com", "token")
	c, ok := g.httpClient.(*http.Client)
	require.True(t, ok, "httpClient should be an *http.Client")
	assert.Equal(t, 30*time.Second, c.Timeout)
}

func TestWebhookNotifier_HasTimeoutClient(t *testing.T) {
	w := NewWebhookNotifier("http://example.com", nil)
	c, ok := w.httpClient.(*http.Client)
	require.True(t, ok, "httpClient should be an *http.Client")
	assert.Equal(t, 30*time.Second, c.Timeout)
}

func TestDiscordNotifier_Name(t *testing.T) {
	d := NewDiscordNotifier("http://example.com")
	assert.Equal(t, "Discord", d.Name())
}

func TestDiscordNotifier_Send_Success(t *testing.T) {
	var receivedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		receivedBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := NewDiscordNotifier(srv.URL)
	summary := &engine.Summary{
		TotalTorrents: 10,
		Removed:       []engine.ActionResult{{TorrentName: "test_torrent", TorrentHash: "abc123"}},
	}

	err := d.Send(summary)
	require.NoError(t, err)
	require.NotNil(t, receivedBody)

	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(receivedBody, &payload))
}

func TestDiscordNotifier_Send_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	d := NewDiscordNotifier(srv.URL)
	summary := &engine.Summary{TotalTorrents: 5}

	err := d.Send(summary)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP 400")
}

func TestDiscordNotifier_Send_ConnectionError(t *testing.T) {
	d := NewDiscordNotifier("http://127.0.0.1:1/notfound")
	summary := &engine.Summary{TotalTorrents: 5}

	err := d.Send(summary)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sending discord message")
}

func TestDiscordNotifier_ColorRedOnErrors(t *testing.T) {
	var receivedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := NewDiscordNotifier(srv.URL)
	summary := &engine.Summary{
		TotalTorrents: 5,
		Errors:        []string{"something went wrong"},
	}

	err := d.Send(summary)
	require.NoError(t, err)

	var payload struct {
		Embeds []struct {
			Color int `json:"color"`
		} `json:"embeds"`
	}
	require.NoError(t, json.Unmarshal(receivedBody, &payload))
	require.Len(t, payload.Embeds, 1)
	assert.Equal(t, 0xff0000, payload.Embeds[0].Color)
}

func TestGotifyNotifier_Name(t *testing.T) {
	g := NewGotifyNotifier("http://example.com", "token123")
	assert.Equal(t, "Gotify", g.Name())
}

func TestGotifyNotifier_Send_Success(t *testing.T) {
	receivedURL := ""
	var receivedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedURL = r.URL.String()
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		receivedBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	g := NewGotifyNotifier(srv.URL, "test-token")
	summary := &engine.Summary{
		TotalTorrents: 10,
		Removed:       []engine.ActionResult{{TorrentName: "t", TorrentHash: "h"}},
	}

	err := g.Send(summary)
	require.NoError(t, err)
	assert.Contains(t, receivedURL, "token=test-token")
	require.NotNil(t, receivedBody)

	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(receivedBody, &payload))
	assert.Equal(t, "seedprune Summary", payload["title"])
}

func TestGotifyNotifier_Send_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	g := NewGotifyNotifier(srv.URL, "token")
	summary := &engine.Summary{TotalTorrents: 5}

	err := g.Send(summary)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP 500")
}

func TestGotifyNotifier_PriorityOnError(t *testing.T) {
	var receivedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	g := NewGotifyNotifier(srv.URL, "token")
	summary := &engine.Summary{
		TotalTorrents: 5,
		Errors:        []string{"fail"},
	}

	err := g.Send(summary)
	require.NoError(t, err)

	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(receivedBody, &payload))
	assert.Equal(t, float64(8), payload["priority"])
}

func TestWebhookNotifier_Name(t *testing.T) {
	w := NewWebhookNotifier("http://example.com", nil)
	assert.Equal(t, "Webhook", w.Name())
}

func TestWebhookNotifier_Send_Success(t *testing.T) {
	receivedHeaders := http.Header{}
	var receivedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHeaders = r.Header
		receivedBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	w := NewWebhookNotifier(srv.URL, map[string]string{"X-Custom": "value"})
	summary := &engine.Summary{
		TotalTorrents: 10,
		Removed:       []engine.ActionResult{{TorrentName: "t", TorrentHash: "h"}},
	}

	err := w.Send(summary)
	require.NoError(t, err)
	assert.Equal(t, "value", receivedHeaders.Get("X-Custom"))

	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal(receivedBody, &payload))
	assert.Equal(t, float64(10), payload["total"])
	assert.Equal(t, float64(1), payload["removed"])
}

func TestWebhookNotifier_Send_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	w := NewWebhookNotifier(srv.URL, nil)
	summary := &engine.Summary{TotalTorrents: 5}

	err := w.Send(summary)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP 404")
}
