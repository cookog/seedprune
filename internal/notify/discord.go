package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/cookog/seedprune/internal/engine"
)

// DiscordNotifier sends results to a Discord webhook.
type DiscordNotifier struct {
	WebhookURL string
	httpClient HTTPDoer
}

// NewDiscordNotifier creates a new Discord notifier.
func NewDiscordNotifier(webhookURL string) *DiscordNotifier {
	return &DiscordNotifier{WebhookURL: webhookURL, httpClient: notifierHTTPClient()}
}

// SetHTTPClient sets the HTTP client used for requests. Exported for test injection.
func (d *DiscordNotifier) SetHTTPClient(c HTTPDoer) { d.httpClient = c }

func (d *DiscordNotifier) Name() string { return "Discord" }

func (d *DiscordNotifier) Send(summary *engine.Summary) error {
	embed := buildDiscordEmbed(summary)

	payload := discordWebhook{
		Embeds: []discordEmbed{embed},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling discord payload: %w", err)
	}

	req, err := http.NewRequest("POST", d.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("creating discord request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("sending discord message: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("discord returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// discordColor picks the embed color based on summary state.
// Green: actions performed with no errors
// Blue: dry run (no actual changes made)
// Amber: no removals (nothing to do, or only notify)
// Red: errors occurred
func discordColor(s *engine.Summary) int {
	if len(s.Errors) > 0 {
		return 0xff0000 // red
	}
	if s.DryRun {
		return 0x3498db // blue
	}
	if len(s.Removed) == 0 {
		return 0xf1c40f // amber
	}
	return 0x27ae60 // green
}

func buildDiscordEmbed(s *engine.Summary) discordEmbed {
	reclaimedGB := float64(s.ReclaimedBytes) / (1024 * 1024 * 1024)
	now := time.Now().UTC().Format(time.RFC3339)

	embed := discordEmbed{
		Author: &discordEmbedAuthor{
			Name: "seedprune",
		},
		Title:     buildDiscordTitle(s),
		Color:     discordColor(s),
		Timestamp: now,
	}

	// ── Fields ──
	var fields []discordEmbedField

	// Disk field
	if s.DiskSpace != nil {
		freeGB := float64(s.DiskSpace.FreeBytes) / (1024 * 1024 * 1024)
		diskVal := fmt.Sprintf("Free: %.1f GB", freeGB)
		if len(s.Removed) > 0 && s.ReclaimedBytes > 0 {
			diskVal += fmt.Sprintf("\nReclaimed: %.1f GB", reclaimedGB)
		}
		fields = append(fields, discordEmbedField{Name: "Disk", Value: diskVal, Inline: true})
	}

	// Rules fields
	rules := s.GroupByRule()
	for _, r := range rules {
		icon := engine.RuleStatusIcon(r.Actions)
		actionType := engine.DominantActionType(r.Actions)
		val := fmt.Sprintf("%s %d", actionType, len(r.Actions))
		fields = append(fields, discordEmbedField{
			Name:   fmt.Sprintf("%s %s", icon, r.Name),
			Value:  val,
			Inline: true,
		})
	}

	// Errors field
	if len(s.Errors) > 0 {
		errVal := ""
		for _, e := range s.Errors {
			errVal += "• " + e + "\n"
		}
		fields = append(fields, discordEmbedField{Name: "Errors", Value: errVal, Inline: false})
	}

	embed.Fields = fields

	// ── Footer ──
	if s.DryRun {
		embed.Footer = &discordEmbedFooter{Text: "Dry run — no changes made"}
	}

	return embed
}

func buildDiscordTitle(s *engine.Summary) string {
	parts := fmt.Sprintf("Checked %d", s.TotalTorrents)
	if len(s.Removed) > 0 {
		parts += fmt.Sprintf(" · Removed %d", len(s.Removed))
	}
	if len(s.Paused) > 0 {
		parts += fmt.Sprintf(" · Paused %d", len(s.Paused))
	}
	if len(s.Tagged) > 0 {
		parts += fmt.Sprintf(" · Tagged %d", len(s.Tagged))
	}
	if len(s.Notified) > 0 {
		parts += fmt.Sprintf(" · Notified %d", len(s.Notified))
	}
	if len(s.Errors) > 0 {
		parts += fmt.Sprintf(" · Errors %d", len(s.Errors))
	}
	return parts
}

type discordWebhook struct {
	Embeds []discordEmbed `json:"embeds"`
}

type discordEmbed struct {
	Author      *discordEmbedAuthor `json:"author,omitempty"`
	Title       string              `json:"title"`
	Description string              `json:"description,omitempty"`
	Color       int                 `json:"color"`
	Fields      []discordEmbedField `json:"fields,omitempty"`
	Footer      *discordEmbedFooter `json:"footer,omitempty"`
	Timestamp   string              `json:"timestamp,omitempty"`
}

type discordEmbedAuthor struct {
	Name string `json:"name"`
}

type discordEmbedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type discordEmbedFooter struct {
	Text string `json:"text"`
}
