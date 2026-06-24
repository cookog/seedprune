package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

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

// webhookRule summarizes actions for a single rule in the webhook payload.
type webhookRule struct {
	Name     string   `json:"name"`
	Action   string   `json:"action"`
	Count    int      `json:"count"`
	Torrents []string `json:"torrents"`
}

// webhookDisk holds disk space info for the webhook payload.
type webhookDisk struct {
	FreeGB      float64 `json:"free_gb"`
	ReclaimedGB float64 `json:"reclaimed_gb,omitempty"`
}

func (w *WebhookNotifier) Send(summary *engine.Summary) error {
	payload := map[string]interface{}{
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"dry_run":   summary.DryRun,
		"text":      engine.FormatSummary(summary),
	}

	// Disk
	if summary.DiskSpace != nil {
		disk := webhookDisk{
			FreeGB: float64(summary.DiskSpace.FreeBytes) / (1024 * 1024 * 1024),
		}
		if len(summary.Removed) > 0 && summary.ReclaimedBytes > 0 {
			disk.ReclaimedGB = float64(summary.ReclaimedBytes) / (1024 * 1024 * 1024)
		}
		payload["disk"] = disk
	}

	// Rules
	rules := summary.GroupByRule()
	if len(rules) > 0 {
		var wr []webhookRule
		for _, r := range rules {
			wrEntry := webhookRule{
				Name:   r.Name,
				Action: engine.DominantActionType(r.Actions),
				Count:  len(r.Actions),
			}
			for _, a := range r.Actions {
				wrEntry.Torrents = append(wrEntry.Torrents, a.TorrentName)
			}
			wr = append(wr, wrEntry)
		}
		payload["rules"] = wr
	}

	// Errors
	if len(summary.Errors) > 0 {
		payload["errors"] = summary.Errors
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
