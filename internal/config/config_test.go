package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadValidConfig(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yml")
	content := `
qbit:
  url: http://localhost:8080
  username: admin
  password: secret
rules:
  - name: cleanup
    action:
      type: remove
`
	err := os.WriteFile(configPath, []byte(content), 0o644)
	require.NoError(t, err)

	cfg, err := Load(configPath)
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:8080", cfg.QBit.URL)
	assert.Equal(t, "admin", cfg.QBit.Username)
	assert.Equal(t, "secret", cfg.QBit.Password)
	require.Len(t, cfg.Rules, 1)
	assert.Equal(t, "cleanup", cfg.Rules[0].Name)
	assert.Equal(t, "remove", cfg.Rules[0].Action.Type)
	// Defaults applied
	assert.Equal(t, "once", cfg.Schedule.Mode)
	assert.True(t, *cfg.Rules[0].Enabled)
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load("/nonexistent/path/config.yml")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading config file")
}

func TestLoadMalformedYAML(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yml")
	err := os.WriteFile(configPath, []byte("qbit: [unclosed"), 0o644)
	require.NoError(t, err)

	_, err = Load(configPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing config")
}

func TestLoadInvalidConfig(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yml")
	content := `
qbit:
  url: ""
rules: []
`
	err := os.WriteFile(configPath, []byte(content), 0o644)
	require.NoError(t, err)

	_, err = Load(configPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "validating config")
}
