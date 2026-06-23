package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/cookog/seedprune/internal/engine"
)

// WebhookNotifier sends results to a generic webhook URL.
type WebhookNotifier struct {
	URL        string
	Headers    map[string]string
	httpClient HTTPDoer
}

// NewWebhookNotifier creates a new generic webhook notifier.
func NewWebhookNotifier(url string, headers map[string]string) *WebhookNotifier {
	return &WebhookNotifier{URL: url, Headers: headers, httpClient: notifierHTTPClient()}
}

// SetHTTPClient sets the HTTP client used for requests. Exported for test injection.
func (w *WebhookNotifier) SetHTTPClient(c HTTPDoer) { w.httpClient = c }

func (w *WebhookNotifier) Name() string { return "Webhook" }

func (w *WebhookNotifier) Send(summary *engine.Summary) error {
	payload := map[string]interface{}{
		"total":   summary.TotalTorrents,
		"removed": len(summary.Removed),
		"paused":  len(summary.Paused),
		"tagged":  len(summary.Tagged),
		"errors":  len(summary.Errors),
		"text":    engine.FormatSummary(summary),
	}
	if summary.DiskSpace != nil {
		payload["free_space_gb"] = float64(summary.DiskSpace.FreeBytes) / (1024 * 1024 * 1024)
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling webhook payload: %w", err)
	}

	req, err := http.NewRequest("POST", w.URL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("creating webhook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range w.Headers {
		req.Header.Set(k, v)
	}

	resp, err := w.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("sending webhook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}
