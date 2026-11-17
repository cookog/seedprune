package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapKeys(t *testing.T) {
	tests := []struct {
		name     string
		m        map[string]bool
		wantKeys []string // expect deterministic sorted output
	}{
		{"empty", map[string]bool{}, []string{}},
		{"single", map[string]bool{"ratio": true}, []string{"ratio"}},
		{"multiple", map[string]bool{"gt": true, "lt": true, "eq": true}, []string{"eq", "gt", "lt"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keys := mapKeys(tt.m)
			assert.Equal(t, tt.wantKeys, keys, "mapKeys must return sorted keys")
		})
	}
}

func TestApplyDefaults(t *testing.T) {
	cfg := &Config{}
	cfg.applyDefaults()

	assert.Equal(t, 30*1_000_000_000, int(cfg.QBit.Timeout))
	assert.Equal(t, 3, cfg.QBit.Retry)
	assert.Equal(t, "once", cfg.Schedule.Mode)
}

func TestApplyDefaultsPreservesExisting(t *testing.T) {
	cfg := &Config{
		QBit:     QBitConfig{Timeout: 10_000_000_000, Retry: 5},
		Schedule: Schedule{Mode: "daemon"},
		Rules: []Rule{
			{Name: "test", Action: Action{Type: "remove"}},
			{Name: "test2", Action: Action{Type: "pause"}, Enabled: boolPtr(false)},
		},
	}
	cfg.applyDefaults()

	assert.Equal(t, 10*1_000_000_000, int(cfg.QBit.Timeout))
	assert.Equal(t, 5, cfg.QBit.Retry)
	assert.Equal(t, "daemon", cfg.Schedule.Mode)
	require.Len(t, cfg.Rules, 2)
	assert.True(t, *cfg.Rules[0].Enabled)
	assert.False(t, *cfg.Rules[1].Enabled)
}

func TestApplyDefaults_DeleteDataFallback(t *testing.T) {
	t.Run("rule not set falls back to global false", func(t *testing.T) {
		cfg := &Config{
			Defaults: Defaults{DeleteData: false},
			Rules:    []Rule{{Name: "test", Action: Action{Type: "remove"}}},
		}
		cfg.applyDefaults()
		assert.False(t, *cfg.Rules[0].Action.DeleteData, "should fall back to defaults.DeleteData=false")
	})

	t.Run("rule not set falls back to global true", func(t *testing.T) {
		cfg := &Config{
			Defaults: Defaults{DeleteData: true},
			Rules:    []Rule{{Name: "test", Action: Action{Type: "remove"}}},
		}
		cfg.applyDefaults()
		assert.True(t, *cfg.Rules[0].Action.DeleteData, "should fall back to defaults.DeleteData=true")
	})

	t.Run("rule explicitly set overrides global", func(t *testing.T) {
		cfg := &Config{
			Defaults: Defaults{DeleteData: true},
			Rules:    []Rule{{Name: "test", Action: Action{Type: "remove", DeleteData: boolPtr(false)}}},
		}
		cfg.applyDefaults()
		assert.False(t, *cfg.Rules[0].Action.DeleteData, "explicit rule setting should override global default")
	})

	t.Run("rule explicitly set to true when global is false", func(t *testing.T) {
		cfg := &Config{
			Defaults: Defaults{DeleteData: false},
			Rules:    []Rule{{Name: "test", Action: Action{Type: "remove", DeleteData: boolPtr(true)}}},
		}
		cfg.applyDefaults()
		assert.True(t, *cfg.Rules[0].Action.DeleteData, "explicit rule setting should override global default")
	})
}

func TestValidateConfig(t *testing.T) {
	t.Run("valid minimal config", func(t *testing.T) {
		cfg := &Config{
			QBit: QBitConfig{
				URL:      "http://localhost:8080",
				Username: "admin",
				Password: "pass",
			},
			Rules: []Rule{
				{Name: "test", Action: Action{Type: "remove"}},
			},
		}
		cfg.applyDefaults()
		assert.NoError(t, cfg.validate())
	})

	t.Run("missing URL", func(t *testing.T) {
		cfg := &Config{
			QBit: QBitConfig{
				Username: "admin",
				Password: "pass",
			},
			Rules: []Rule{
				{Name: "test", Action: Action{Type: "remove"}},
			},
		}
		assert.ErrorContains(t, cfg.validate(), "qbit.url is required")
	})

	t.Run("missing username without bypass", func(t *testing.T) {
		cfg := &Config{
			QBit: QBitConfig{
				URL:      "http://localhost:8080",
				Password: "pass",
			},
			Rules: []Rule{
				{Name: "test", Action: Action{Type: "remove"}},
			},
		}
		assert.ErrorContains(t, cfg.validate(), "qbit.username is required")
	})

	t.Run("missing password without bypass", func(t *testing.T) {
		cfg := &Config{
			QBit: QBitConfig{
				URL:      "http://localhost:8080",
				Username: "admin",
			},
			Rules: []Rule{
				{Name: "test", Action: Action{Type: "remove"}},
			},
		}
		assert.ErrorContains(t, cfg.validate(), "qbit.password is required")
	})

	t.Run("bypass auth skips credential check", func(t *testing.T) {
		cfg := &Config{
			QBit: QBitConfig{
				URL:        "http://localhost:8080",
				BypassAuth: true,
			},
			Rules: []Rule{
				{Name: "test", Action: Action{Type: "remove"}},
			},
		}
		cfg.applyDefaults()
		assert.NoError(t, cfg.validate())
	})

	t.Run("invalid schedule mode", func(t *testing.T) {
		cfg := &Config{
			QBit: QBitConfig{
				URL:      "http://localhost:8080",
				Username: "admin",
				Password: "pass",
			},
			Schedule: Schedule{Mode: "cron"},
			Rules: []Rule{
				{Name: "test", Action: Action{Type: "remove"}},
			},
		}
		assert.ErrorContains(t, cfg.validate(), "schedule.mode must be 'once' or 'daemon'")
	})

	t.Run("daemon mode requires interval", func(t *testing.T) {
		cfg := &Config{
			QBit: QBitConfig{
				URL:      "http://localhost:8080",
				Username: "admin",
				Password: "pass",
			},
			Schedule: Schedule{Mode: "daemon"},
			Rules: []Rule{
				{Name: "test", Action: Action{Type: "remove"}},
			},
		}
		assert.ErrorContains(t, cfg.validate(), "schedule.interval is required for daemon mode")
	})

	t.Run("no rules", func(t *testing.T) {
		cfg := &Config{
			QBit: QBitConfig{
				URL:      "http://localhost:8080",
				Username: "admin",
				Password: "pass",
			},
		}
		cfg.applyDefaults()
		assert.ErrorContains(t, cfg.validate(), "at least one rule is required")
	})

	t.Run("rule missing name", func(t *testing.T) {
		cfg := &Config{
			QBit: QBitConfig{
				URL:      "http://localhost:8080",
				Username: "admin",
				Password: "pass",
			},
			Rules: []Rule{
				{Action: Action{Type: "remove"}},
			},
		}
		cfg.applyDefaults()
		assert.ErrorContains(t, cfg.validate(), "rule[0]: name is required")
	})
}

func TestValidateAction(t *testing.T) {
	tests := []struct {
		name      string
		action    Action
		expectErr string
	}{
		{"valid remove", Action{Type: "remove"}, ""},
		{"valid pause", Action{Type: "pause"}, ""},
		{"valid tag", Action{Type: "tag", TagWith: "foo"}, ""},
		{"valid notify_only", Action{Type: "notify_only"}, ""},
		{"invalid type", Action{Type: "delete"}, "action.type must be one of"},
		{"tag without tag_with", Action{Type: "tag"}, "tag_with is required when action.type is 'tag'"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateAction(tt.action, 0)
			if tt.expectErr == "" {
				assert.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectErr)
			}
		})
	}
}

func TestValidateConditionNode(t *testing.T) {
	t.Run("valid leaf", func(t *testing.T) {
		n := &ConditionNode{Field: "ratio", Op: "lt", Value: float64(1.0)}
		assert.NoError(t, validateConditionNode(n, "test"))
	})

	t.Run("valid disk_space", func(t *testing.T) {
		n := &ConditionNode{DiskSpace: &DiskSpaceCondition{MinFreeGB: int64Ptr(10)}}
		assert.NoError(t, validateConditionNode(n, "test"))
	})

	t.Run("valid disk_space percent with path", func(t *testing.T) {
		pct := 10.0
		n := &ConditionNode{DiskSpace: &DiskSpaceCondition{Path: "/downloads", MinFreePercent: &pct}}
		assert.NoError(t, validateConditionNode(n, "test"))
	})

	t.Run("disk_space percent without path", func(t *testing.T) {
		pct := 10.0
		n := &ConditionNode{DiskSpace: &DiskSpaceCondition{MinFreePercent: &pct}}
		assert.ErrorContains(t, validateConditionNode(n, "test"), "min_free_percent requires 'path'")
	})

	t.Run("disk_space without thresholds", func(t *testing.T) {
		n := &ConditionNode{DiskSpace: &DiskSpaceCondition{}}
		assert.ErrorContains(t, validateConditionNode(n, "test"), "requires min_free_gb and/or min_free_percent")
	})

	t.Run("valid AND", func(t *testing.T) {
		n := &ConditionNode{
			All: []ConditionNode{
				{Field: "ratio", Op: "lt", Value: float64(1.0)},
				{Field: "size_gb", Op: "gt", Value: float64(5)},
			},
		}
		assert.NoError(t, validateConditionNode(n, "test"))
	})

	t.Run("valid OR", func(t *testing.T) {
		n := &ConditionNode{
			Any: []ConditionNode{
				{Field: "ratio", Op: "lt", Value: float64(1.0)},
			},
		}
		assert.NoError(t, validateConditionNode(n, "test"))
	})

	t.Run("valid NOT", func(t *testing.T) {
		n := &ConditionNode{
			Not: &ConditionNode{Field: "ratio", Op: "lt", Value: float64(1.0)},
		}
		assert.NoError(t, validateConditionNode(n, "test"))
	})

	t.Run("empty node", func(t *testing.T) {
		n := &ConditionNode{}
		assert.ErrorContains(t, validateConditionNode(n, "test"), "must have at least one")
	})

	t.Run("mixed logic and leaf", func(t *testing.T) {
		n := &ConditionNode{
			All:   []ConditionNode{{Field: "ratio", Op: "lt", Value: float64(1.0)}},
			Field: "ratio", Op: "lt", Value: float64(1.0),
		}
		assert.ErrorContains(t, validateConditionNode(n, "test"), "must not combine")
	})

	t.Run("unknown field", func(t *testing.T) {
		n := &ConditionNode{Field: "bogus", Op: "gt", Value: float64(1)}
		assert.ErrorContains(t, validateConditionNode(n, "test"), "unknown field 'bogus'")
	})

	t.Run("missing op", func(t *testing.T) {
		n := &ConditionNode{Field: "ratio", Value: float64(1.0)}
		assert.ErrorContains(t, validateConditionNode(n, "test"), "op is required")
	})

	t.Run("unknown op", func(t *testing.T) {
		n := &ConditionNode{Field: "ratio", Op: "bogus", Value: float64(1.0)}
		assert.ErrorContains(t, validateConditionNode(n, "test"), "unknown operator 'bogus'")
	})

	t.Run("recursive AND validation", func(t *testing.T) {
		n := &ConditionNode{
			All: []ConditionNode{
				{Field: "bogus", Op: "gt", Value: float64(1)},
			},
		}
		assert.ErrorContains(t, validateConditionNode(n, "test"), "unknown field 'bogus'")
	})

	t.Run("recursive NOT validation", func(t *testing.T) {
		n := &ConditionNode{
			Not: &ConditionNode{Field: "bogus", Op: "gt", Value: float64(1)},
		}
		assert.ErrorContains(t, validateConditionNode(n, "test"), "unknown field 'bogus'")
	})
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	return p
}

const envTestBaseConfig = `
qbit:
  url: http://localhost:8080
  username: admin
  password: $SEEDPRUNE_TEST_QBIT_PASS
schedule:
  mode: once
rules:
  - name: r1
    condition:
      field: ratio
      op: gt
      value: 2
    action:
      type: remove
notifications:
  gotify:
    url: http://localhost:8081
    token: ${SEEDPRUNE_TEST_GOTIFY_TOKEN}
`

func TestLoad_ExpandsEnvVars(t *testing.T) {
	t.Setenv("SEEDPRUNE_TEST_QBIT_PASS", "s3cret")
	t.Setenv("SEEDPRUNE_TEST_GOTIFY_TOKEN", "tok-123")

	cfg, err := Load(writeConfig(t, envTestBaseConfig))
	require.NoError(t, err)
	assert.Equal(t, "s3cret", cfg.QBit.Password, "$VAR form should expand")
	assert.Equal(t, "tok-123", cfg.Notifications.Gotify.Token, "${VAR} form should expand")
}

func TestLoad_UnsetEnvVarFails(t *testing.T) {
	_, err := Load(writeConfig(t, envTestBaseConfig)) // no t.Setenv — vars unset
	require.Error(t, err)
	assert.ErrorContains(t, err, "unset environment variable")
	assert.ErrorContains(t, err, "SEEDPRUNE_TEST_GOTIFY_TOKEN")
	assert.ErrorContains(t, err, "SEEDPRUNE_TEST_QBIT_PASS")
}

func TestLoad_EmptyEnvVarAllowed(t *testing.T) {
	// Set-but-empty is distinct from unset: it expands to "" and any
	// requirement for a non-empty value is caught by validation instead.
	t.Setenv("SEEDPRUNE_TEST_QBIT_PASS", "")
	t.Setenv("SEEDPRUNE_TEST_GOTIFY_TOKEN", "tok")

	_, err := Load(writeConfig(t, envTestBaseConfig))
	require.Error(t, err)
	assert.ErrorContains(t, err, "qbit.password is required")
}

func TestLoad_LiteralDollarNotIdentifiedAsVar(t *testing.T) {
	// A '$' not followed by a letter, digit, or '_' is left alone.
	t.Setenv("SEEDPRUNE_TEST_QBIT_PASS", "pass")
	t.Setenv("SEEDPRUNE_TEST_GOTIFY_TOKEN", "tok")

	cfg, err := Load(writeConfig(t, strings.Replace(envTestBaseConfig, "value: 2", "value: 2 # cost: $ (five dollars)", 1)))
	require.NoError(t, err)
	assert.Equal(t, "pass", cfg.QBit.Password)
}

func boolPtr(b bool) *bool    { return &b }
func int64Ptr(i int64) *int64 { return &i }
