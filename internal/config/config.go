package config

import "time"

// Config is the top-level configuration structure.
type Config struct {
	QBit          QBitConfig     `yaml:"qbit"`
	Schedule      Schedule       `yaml:"schedule"`
	Defaults      Defaults       `yaml:"defaults"`
	Notifications *Notifications `yaml:"notifications,omitempty"`
	Rules         []Rule         `yaml:"rules"`
}

// QBitConfig holds connection details for qBittorrent.
type QBitConfig struct {
	URL        string        `yaml:"url"`
	Username   string        `yaml:"username"`
	Password   string        `yaml:"password"`
	BypassAuth bool          `yaml:"bypass_auth"` // skip login when qBittorrent has bypass enabled
	Timeout    time.Duration `yaml:"timeout"`     // e.g. "30s"
	Retry      int           `yaml:"retry"`       // number of retry attempts
}

// Schedule configures how often the tool runs.
type Schedule struct {
	Mode       string        `yaml:"mode"`         // "once" or "daemon"
	Interval   time.Duration `yaml:"interval"`     // daemon mode poll interval
	RunOnStart bool          `yaml:"run_on_start"` // run immediately on startup
}

// Defaults holds global default behaviors.
type Defaults struct {
	DeleteData bool `yaml:"delete_data"`
	DryRun     bool `yaml:"dry_run"`
}

// Notifications holds notification channel configuration.
type Notifications struct {
	Discord *DiscordNotifier `yaml:"discord,omitempty"`
	Gotify  *GotifyNotifier  `yaml:"gotify,omitempty"`
	Webhook *WebhookNotifier `yaml:"webhook,omitempty"`
}

// DiscordNotifier sends messages via Discord webhook.
type DiscordNotifier struct {
	WebhookURL string `yaml:"webhook_url"`
}

// GotifyNotifier sends messages via Gotify.
type GotifyNotifier struct {
	URL   string `yaml:"url"`
	Token string `yaml:"token"`
}

// WebhookNotifier sends messages via a generic webhook.
type WebhookNotifier struct {
	URL     string            `yaml:"url"`
	Headers map[string]string `yaml:"headers,omitempty"`
}

// Rule defines a single removal strategy.
type Rule struct {
	Name        string         `yaml:"name"`
	Description string         `yaml:"description,omitempty"`
	Enabled     *bool          `yaml:"enabled,omitempty"` // default true
	Filters     *RuleFilters   `yaml:"filters,omitempty"`
	Condition   *ConditionNode `yaml:"condition,omitempty"`
	Strategy    string         `yaml:"strategy,omitempty"` // disk space removal strategy
	Action      Action         `yaml:"action"`
}

// RuleFilters narrows which torrents a rule applies to.
type RuleFilters struct {
	Categories         []string `yaml:"categories,omitempty"`
	ExcludedCategories []string `yaml:"excluded_categories,omitempty"`
	Trackers           []string `yaml:"trackers,omitempty"`
	ExcludedTrackers   []string `yaml:"excluded_trackers,omitempty"`
	Status             []string `yaml:"status,omitempty"`
	ExcludedStatus     []string `yaml:"excluded_status,omitempty"`
	Tags               []string `yaml:"tags,omitempty"`
	ExcludedTags       []string `yaml:"excluded_tags,omitempty"`
}

// Action defines what to do with matching torrents.
type Action struct {
	Type       string `yaml:"type"`                  // "remove", "pause", "tag", "notify_only"
	DeleteData *bool  `yaml:"delete_data,omitempty"` // only for "remove"; nil means use defaults.delete_data
	TagWith    string `yaml:"tag_with,omitempty"`    // only for "tag"
}

// ConditionNode is a recursive condition tree supporting AND/OR/NOT logic.
// Exactly one of All, Any, Not, or Field should be set.
type ConditionNode struct {
	All       []ConditionNode     `yaml:"all,omitempty"`        // AND — all must be true
	Any       []ConditionNode     `yaml:"any,omitempty"`        // OR — at least one must be true
	Not       *ConditionNode      `yaml:"not,omitempty"`        // NOT — negate the result
	Field     string              `yaml:"field,omitempty"`      // field name for leaf condition
	Op        string              `yaml:"op,omitempty"`         // operator: gt, gte, lt, lte, eq, neq
	Value     interface{}         `yaml:"value,omitempty"`      // comparison value (float64, int, string)
	DiskSpace *DiskSpaceCondition `yaml:"disk_space,omitempty"` // disk space check (leaf only)
}

// DiskSpaceCondition triggers when free disk space falls below a threshold.
type DiskSpaceCondition struct {
	Path           string   `yaml:"path"`                       // path to check
	MinFreeGB      *int64   `yaml:"min_free_gb,omitempty"`      // absolute minimum in GiB
	MinFreePercent *float64 `yaml:"min_free_percent,omitempty"` // % of total disk
}
