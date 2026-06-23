package engine

import (
	"strings"
	"testing"

	"github.com/cookog/seedprune/internal/config"
	"github.com/stretchr/testify/assert"
)

func TestExtractHashes(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		hashes := extractHashes(nil)
		assert.Empty(t, hashes)
	})

	t.Run("single", func(t *testing.T) {
		results := []ActionResult{{TorrentHash: "abc123"}}
		hashes := extractHashes(results)
		assert.Equal(t, []string{"abc123"}, hashes)
	})

	t.Run("multiple", func(t *testing.T) {
		results := []ActionResult{
			{TorrentHash: "aaa"},
			{TorrentHash: "bbb"},
			{TorrentHash: "ccc"},
		}
		hashes := extractHashes(results)
		assert.Equal(t, []string{"aaa", "bbb", "ccc"}, hashes)
	})
}

func TestFormatSummary(t *testing.T) {
	t.Run("empty summary", func(t *testing.T) {
		s := &Summary{TotalTorrents: 10}
		out := FormatSummary(s)
		assert.Contains(t, out, "Total torrents checked: 10")
		assert.Contains(t, out, "Removed: 0")
		assert.Contains(t, out, "Paused: 0")
		assert.Contains(t, out, "Errors: 0")
	})

	t.Run("with actions", func(t *testing.T) {
		s := &Summary{
			TotalTorrents: 5,
			Removed: []ActionResult{
				{RuleName: "cleanup", TorrentName: "Movie A", TorrentHash: "h1", Reason: "low ratio"},
			},
			Paused: []ActionResult{
				{RuleName: "slowdown", TorrentName: "Movie B", TorrentHash: "h2", Reason: "idle"},
			},
			Tagged: []ActionResult{
				{RuleName: "label", TorrentName: "Movie C", TorrentHash: "h3", Reason: "tagged with 'hd'"},
			},
		}
		out := FormatSummary(s)
		assert.Contains(t, out, "Removed: 1")
		assert.Contains(t, out, "Paused: 1")
		assert.Contains(t, out, "Tagged: 1")
		assert.Contains(t, out, "Movie A")
		assert.Contains(t, out, "low ratio")
	})

	t.Run("with disk space", func(t *testing.T) {
		s := &Summary{
			TotalTorrents: 0,
			DiskSpace:     &DiskSpaceInfo{FreeBytes: 10737418240}, // 10 GB
		}
		out := FormatSummary(s)
		assert.Contains(t, out, "Free disk space: 10.0 GB")
	})

	t.Run("with errors", func(t *testing.T) {
		s := &Summary{
			TotalTorrents: 1,
			Errors:        []string{"something went wrong"},
		}
		out := FormatSummary(s)
		assert.Contains(t, out, "Errors: 1")
		assert.Contains(t, out, "something went wrong")
	})

	t.Run("with notify-only", func(t *testing.T) {
		s := &Summary{
			TotalTorrents: 1,
			Notified:      []ActionResult{{TorrentName: "test"}},
		}
		out := FormatSummary(s)
		assert.Contains(t, out, "Notify-only: 1")
	})
}

func TestHasDiskSpaceCondition(t *testing.T) {
	t.Run("nil node", func(t *testing.T) {
		assert.False(t, hasDiskSpaceCondition(nil))
	})

	t.Run("direct disk_space", func(t *testing.T) {
		n := &config.ConditionNode{DiskSpace: &config.DiskSpaceCondition{MinFreeGB: ptrInt64(10)}}
		assert.True(t, hasDiskSpaceCondition(n))
	})

	t.Run("nested in AND", func(t *testing.T) {
		n := &config.ConditionNode{
			All: []config.ConditionNode{
				{Field: "ratio", Op: "lt", Value: float64(1.0)},
				{DiskSpace: &config.DiskSpaceCondition{MinFreeGB: ptrInt64(10)}},
			},
		}
		assert.True(t, hasDiskSpaceCondition(n))
	})

	t.Run("nested in OR", func(t *testing.T) {
		n := &config.ConditionNode{
			Any: []config.ConditionNode{
				{DiskSpace: &config.DiskSpaceCondition{MinFreeGB: ptrInt64(10)}},
			},
		}
		assert.True(t, hasDiskSpaceCondition(n))
	})

	t.Run("nested in NOT", func(t *testing.T) {
		n := &config.ConditionNode{
			Not: &config.ConditionNode{DiskSpace: &config.DiskSpaceCondition{MinFreeGB: ptrInt64(10)}},
		}
		assert.True(t, hasDiskSpaceCondition(n))
	})

	t.Run("no disk_space", func(t *testing.T) {
		n := &config.ConditionNode{Field: "ratio", Op: "lt", Value: float64(1.0)}
		assert.False(t, hasDiskSpaceCondition(n))
	})
}

func TestFindDiskSpaceCondition(t *testing.T) {
	t.Run("nil node", func(t *testing.T) {
		assert.Nil(t, findDiskSpaceCondition(nil))
	})

	t.Run("direct disk_space", func(t *testing.T) {
		dc := &config.DiskSpaceCondition{MinFreeGB: ptrInt64(10)}
		n := &config.ConditionNode{DiskSpace: dc}
		assert.Equal(t, dc, findDiskSpaceCondition(n))
	})

	t.Run("nested in AND", func(t *testing.T) {
		dc := &config.DiskSpaceCondition{MinFreeGB: ptrInt64(20)}
		n := &config.ConditionNode{
			All: []config.ConditionNode{
				{Field: "ratio", Op: "lt", Value: float64(1.0)},
				{DiskSpace: dc},
			},
		}
		assert.Equal(t, dc, findDiskSpaceCondition(n))
	})

	t.Run("nested in OR", func(t *testing.T) {
		dc := &config.DiskSpaceCondition{MinFreeGB: ptrInt64(30)}
		n := &config.ConditionNode{
			Any: []config.ConditionNode{
				{DiskSpace: dc},
			},
		}
		assert.Equal(t, dc, findDiskSpaceCondition(n))
	})

	t.Run("finds first in AND", func(t *testing.T) {
		dc1 := &config.DiskSpaceCondition{MinFreeGB: ptrInt64(10)}
		dc2 := &config.DiskSpaceCondition{MinFreeGB: ptrInt64(20)}
		n := &config.ConditionNode{
			All: []config.ConditionNode{
				{DiskSpace: dc1},
				{DiskSpace: dc2},
			},
		}
		assert.Equal(t, dc1, findDiskSpaceCondition(n))
	})

	t.Run("not found", func(t *testing.T) {
		n := &config.ConditionNode{
			All: []config.ConditionNode{
				{Field: "ratio", Op: "lt", Value: float64(1.0)},
			},
		}
		assert.Nil(t, findDiskSpaceCondition(n))
	})
}

func ptrInt64(i int64) *int64 { return &i }

func TestFormatSummaryUsesBuilder(t *testing.T) {
	s := &Summary{
		TotalTorrents: 100,
		Removed:       make([]ActionResult, 3),
	}
	out := FormatSummary(s)
	assert.True(t, strings.HasPrefix(out, "=== seedprune Summary ==="))
}
