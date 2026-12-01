package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/cookog/seedprune/internal/config"
	"github.com/cookog/seedprune/internal/engine"
	"github.com/cookog/seedprune/internal/notify"
	"github.com/cookog/seedprune/internal/qbittorrent"
	"github.com/cookog/seedprune/internal/scheduler"
	"github.com/cookog/seedprune/internal/version"

	"gopkg.in/yaml.v3"
)

func main() {
	configPath := flag.String("config", envOr("SEEDPRUNE_CONFIG", "config.yml"), "Path to YAML configuration file (default: $SEEDPRUNE_CONFIG or config.yml)")
	dryRun := flag.Bool("dry-run", false, "Preview what would be removed without actually doing it")
	view := flag.Bool("view", false, "Print the parsed configuration (with defaults applied) and exit")
	testNotify := flag.Bool("test-notify", false, "Send a test message to all configured notifiers and exit")
	showVersion := flag.Bool("version", false, "Print version information and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version.String())
		return
	}

	logger := log.New(os.Stdout, "[seedprune] ", log.LstdFlags|log.Lmsgprefix)

	// Load config
	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Fatalf("Failed to load config: %v", err)
	}
	logger.Printf("Loaded config from %s with %d rules", *configPath, len(cfg.Rules))

	// The config holds a qBittorrent password in plaintext. Warn if the file
	// is readable by group or others so operators can tighten permissions.
	if fi, statErr := os.Stat(*configPath); statErr == nil {
		if mode := fi.Mode().Perm(); mode&0o044 != 0 {
			logger.Printf("WARNING: config file %s is readable by group/others (mode %#o) and contains credentials — consider 'chmod 600 %s'", *configPath, mode, *configPath)
		}
	}

	// --view: print the parsed configuration (with defaults applied) and exit.
	if *view {
		out, marshalErr := yaml.Marshal(cfg)
		if marshalErr != nil {
			logger.Fatalf("Failed to marshal config for --view: %v", marshalErr)
		}
		fmt.Print(string(out))
		return
	}

	// Build notifiers
	notifiers := buildNotifiers(cfg, logger)

	// --test-notify: send a test message and exit
	if *testNotify {
		runTestNotify(notifiers, logger)
		return
	}

	// CLI --dry-run overrides config default
	effectiveDryRun := *dryRun || cfg.Defaults.DryRun
	if effectiveDryRun {
		logger.Println("*** DRY RUN MODE — no torrents will be removed ***")
	}

	// Create qBittorrent client
	client := qbittorrent.NewClient(cfg.QBit.URL, cfg.QBit.Username, cfg.QBit.Password, cfg.QBit.BypassAuth, cfg.QBit.Timeout, cfg.QBit.Retry)

	// Login (or skip if bypass_auth is enabled)
	logger.Printf("Connecting to qBittorrent at %s...", cfg.QBit.URL)
	if cfg.QBit.BypassAuth {
		logger.Println("Bypass authentication enabled — skipping login")
	} else {
		if err := client.Login(); err != nil {
			logger.Fatalf("Failed to login to qBittorrent: %v", err)
		}
		logger.Println("Successfully authenticated with qBittorrent")
	}

	// Create engine
	eng := engine.NewEngine(client, cfg, effectiveDryRun, logger)

	// Start scheduler
	sched := scheduler.New(eng, cfg, notifiers, logger)
	if err := sched.Start(); err != nil {
		logger.Fatalf("Error during execution: %v", err)
	}
}

func buildNotifiers(cfg *config.Config, logger *log.Logger) []notify.Notifier {
	var notifiers []notify.Notifier

	if cfg.Notifications == nil {
		return notifiers
	}

	if cfg.Notifications.Discord != nil {
		notifiers = append(notifiers, notify.NewDiscordNotifier(cfg.Notifications.Discord.WebhookURL))
		logger.Println("Discord notifications enabled")
	}

	if cfg.Notifications.Gotify != nil {
		notifiers = append(notifiers, notify.NewGotifyNotifier(cfg.Notifications.Gotify.URL, cfg.Notifications.Gotify.Token))
		logger.Println("Gotify notifications enabled")
	}

	if cfg.Notifications.Webhook != nil {
		notifiers = append(notifiers, notify.NewWebhookNotifier(cfg.Notifications.Webhook.URL, cfg.Notifications.Webhook.Headers))
		logger.Println("Webhook notifications enabled")
	}

	return notifiers
}

func runTestNotify(notifiers []notify.Notifier, logger *log.Logger) {
	if len(notifiers) == 0 {
		logger.Println("No notification channels configured — nothing to test.")
		logger.Println("Add a 'notifications' section to your config.yml (discord, gotify, or webhook).")
		return
	}

	logger.Printf("Testing %d notification channel(s)...\n", len(notifiers))

	// Build a dummy summary with a test message
	testSummary := &engine.Summary{
		TotalTorrents: 0,
		Removed:       []engine.ActionResult{},
		Paused:        []engine.ActionResult{},
		Errors:        []string{},
	}

	allOk := true
	for _, n := range notifiers {
		logger.Printf("  Sending test to %s...", n.Name())
		if err := n.Send(testSummary); err != nil {
			logger.Printf("  ❌ %s FAILED: %v", n.Name(), err)
			allOk = false
		} else {
			logger.Printf("  ✅ %s OK", n.Name())
		}
	}

	if allOk {
		logger.Println("All notification tests passed.")
	} else {
		logger.Println("One or more notification tests failed — check your config.")
	}
}

// envOr returns the value of environment variable key if it is set and
// non-empty, otherwise fallback. This lets the Dockerfile's SEEDPRUNE_CONFIG
// ENV actually change the default config path.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
