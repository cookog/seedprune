package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/cookog/seedprune/internal/engine"
)

// DiscordNotifier sends results to a Discord webhook.
type DiscordNotifier struct {
	WebhookURL string
}

// NewDiscordNotifier creates a new Discord notifier.
func NewDiscordNotifier(webhookURL string) *DiscordNotifier {
	return &DiscordNotifier{WebhookURL: webhookURL}
}

func (d *DiscordNotifier) Name() string { return "Discord" }

func (d *DiscordNotifier) Send(summary *engine.Summary) error {
	embed := discordEmbed{
		Title:       "seedprune Summary",
		Description: buildDiscordDescription(summary),
		Color:       0x00ff00,
	}
	if len(summary.Errors) > 0 {
		embed.Color = 0xff0000
	}

	payload := discordWebhook{
		Embeds: []discordEmbed{embed},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling discord payload: %w", err)
	}

	resp, err := http.Post(d.WebhookURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("sending discord message: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("discord returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func buildDiscordDescription(s *engine.Summary) string {
	desc := fmt.Sprintf("**Total checked:** %d\n", s.TotalTorrents)
	desc += fmt.Sprintf("**Removed:** %d\n", len(s.Removed))
	desc += fmt.Sprintf("**Paused:** %d\n", len(s.Paused))
	desc += fmt.Sprintf("**Errors:** %d\n", len(s.Errors))

	if s.DiskSpace != nil {
		freeGB := float64(s.DiskSpace.FreeBytes) / (1024 * 1024 * 1024)
		desc += fmt.Sprintf("**Free space:** %.1f GB\n", freeGB)
	}

	if len(s.Removed) > 0 {
		desc += "\n**Removed:**\n"
		for _, r := range s.Removed {
			desc += fmt.Sprintf("- %s\n", r.TorrentName)
		}
	}
	return desc
}

type discordWebhook struct {
	Embeds []discordEmbed `json:"embeds"`
}

type discordEmbed struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Color       int    `json:"color"`
}
