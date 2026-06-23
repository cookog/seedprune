package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/cookog/seedprune/internal/engine"
)

// GotifyNotifier sends results via Gotify.
type GotifyNotifier struct {
	URL        string
	Token      string
	httpClient HTTPDoer
}

// NewGotifyNotifier creates a new Gotify notifier.
func NewGotifyNotifier(url, token string) *GotifyNotifier {
	return &GotifyNotifier{URL: strings.TrimRight(url, "/"), Token: token, httpClient: notifierHTTPClient()}
}

// SetHTTPClient sets the HTTP client used for requests. Exported for test injection.
func (g *GotifyNotifier) SetHTTPClient(c HTTPDoer) { g.httpClient = c }

func (g *GotifyNotifier) Name() string { return "Gotify" }

func (g *GotifyNotifier) Send(summary *engine.Summary) error {
	title := "seedprune Summary"
	msg := engine.FormatSummary(summary)
	priority := 5
	if len(summary.Errors) > 0 {
		priority = 8
	}

	payload := map[string]interface{}{
		"title":    title,
		"message":  msg,
		"priority": priority,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling gotify payload: %w", err)
	}

	req, err := http.NewRequest("POST", g.URL+"/message?token="+g.Token, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("creating gotify request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("sending gotify message: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("gotify returned HTTP %d", resp.StatusCode)
	}
	return nil
}
