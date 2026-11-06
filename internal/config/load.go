package config

import (
	"fmt"
	"os"
	"sort"

	"gopkg.in/yaml.v3"
)

// Load reads and parses a YAML config file, applying defaults and validation.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	// Apply defaults
	cfg.applyDefaults()

	// Validate
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("validating config: %w", err)
	}

	return &cfg, nil
}

func (c *Config) applyDefaults() {
	if c.QBit.Timeout == 0 {
		c.QBit.Timeout = 30_000_000_000 // 30s as nanoseconds (time.Duration is ns)
	}
	if c.QBit.Retry == 0 {
		c.QBit.Retry = 3
	}
	if c.Schedule.Mode == "" {
		c.Schedule.Mode = "once"
	}
	for i := range c.Rules {
		if c.Rules[i].Enabled == nil {
			enabled := true
			c.Rules[i].Enabled = &enabled
		}
		if c.Rules[i].Action.DeleteData == nil {
			c.Rules[i].Action.DeleteData = &c.Defaults.DeleteData
		}
	}
}

func (c *Config) validate() error {
	// QBit connection
	if c.QBit.URL == "" {
		return fmt.Errorf("qbit.url is required")
	}
	if !c.QBit.BypassAuth {
		if c.QBit.Username == "" {
			return fmt.Errorf("qbit.username is required (unless bypass_auth is true)")
		}
		if c.QBit.Password == "" {
			return fmt.Errorf("qbit.password is required (unless bypass_auth is true)")
		}
	}

	// Schedule
	switch c.Schedule.Mode {
	case "once", "daemon":
	default:
		return fmt.Errorf("schedule.mode must be 'once' or 'daemon', got '%s'", c.Schedule.Mode)
	}
	if c.Schedule.Mode == "daemon" && c.Schedule.Interval <= 0 {
		return fmt.Errorf("schedule.interval is required for daemon mode")
	}

	// Rules
	if len(c.Rules) == 0 {
		return fmt.Errorf("at least one rule is required")
	}
	for i, rule := range c.Rules {
		if rule.Name == "" {
			return fmt.Errorf("rule[%d]: name is required", i)
		}
		if err := validateAction(rule.Action, i); err != nil {
			return err
		}
		if rule.Condition != nil {
			if err := validateConditionNode(rule.Condition, fmt.Sprintf("rule[%d].condition", i)); err != nil {
				return err
			}
		}
	}

	return nil
}

func validateAction(a Action, ruleIdx int) error {
	switch a.Type {
	case "remove", "pause", "tag", "notify_only":
	default:
		return fmt.Errorf("rule[%d].action.type must be one of: remove, pause, tag, notify_only", ruleIdx)
	}
	if a.Type == "tag" && a.TagWith == "" {
		return fmt.Errorf("rule[%d].action.tag_with is required when action.type is 'tag'", ruleIdx)
	}
	return nil
}

var validFields = map[string]bool{
	"ratio":                   true,
	"seeding_time_hours":      true,
	"time_active_hours":       true,
	"added_hours":             true,
	"size_gb":                 true,
	"uploaded_gb":             true,
	"downloaded_gb":           true,
	"upload_speed_kbps":       true,
	"download_speed_kbps":     true,
	"avg_upload_speed_kbps":   true,
	"avg_download_speed_kbps": true,
	"progress":                true,
	"num_seeds":               true,
	"num_leechs":              true,
	"num_complete":            true,
	"num_incomplete":          true,
	"last_activity_hours":     true,
}

var validOps = map[string]bool{
	"gt":  true,
	"gte": true,
	"lt":  true,
	"lte": true,
	"eq":  true,
	"neq": true,
}

func validateConditionNode(n *ConditionNode, path string) error {
	nonNil := 0
	if len(n.All) > 0 {
		nonNil++
	}
	if len(n.Any) > 0 {
		nonNil++
	}
	if n.Not != nil {
		nonNil++
	}
	if n.Field != "" || n.Op != "" || n.Value != nil || n.DiskSpace != nil {
		nonNil++
	}

	if nonNil == 0 {
		return fmt.Errorf("%s: condition node must have at least one of all, any, not, field/op/value, or disk_space", path)
	}
	if nonNil > 1 {
		return fmt.Errorf("%s: condition node must not combine logical operators (all/any/not) with a leaf condition (field/disk_space)", path)
	}

	// Validate logical branches
	for i := range n.All {
		if err := validateConditionNode(&n.All[i], fmt.Sprintf("%s.all[%d]", path, i)); err != nil {
			return err
		}
	}
	for i := range n.Any {
		if err := validateConditionNode(&n.Any[i], fmt.Sprintf("%s.any[%d]", path, i)); err != nil {
			return err
		}
	}
	if n.Not != nil {
		if err := validateConditionNode(n.Not, fmt.Sprintf("%s.not", path)); err != nil {
			return err
		}
	}

	// Validate leaf condition
	if n.Field != "" {
		if !validFields[n.Field] {
			return fmt.Errorf("%s: unknown field '%s'. Valid fields: %v", path, n.Field, mapKeys(validFields))
		}
		if n.Op == "" {
			return fmt.Errorf("%s: op is required for field condition", path)
		}
		if !validOps[n.Op] {
			return fmt.Errorf("%s: unknown operator '%s'. Valid operators: %v", path, n.Op, mapKeys(validOps))
		}
	}
	if n.DiskSpace != nil {
		dc := n.DiskSpace
		if dc.MinFreeGB == nil && dc.MinFreePercent == nil {
			return fmt.Errorf("%s: disk_space condition requires min_free_gb and/or min_free_percent", path)
		}
		if dc.MinFreePercent != nil && dc.Path == "" {
			return fmt.Errorf("%s: min_free_percent requires 'path' to be set (qBittorrent does not report total disk size)", path)
		}
	}
	return nil
}

func mapKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
