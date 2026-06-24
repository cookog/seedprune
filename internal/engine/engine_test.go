package engine

import (
	"strings"
	"testing"

	"github.com/cookog/seedprune/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
		assert.Contains(t, out, "Activity")
		assert.Contains(t, out, "Checked: 10")
		assert.Contains(t, out, "Removed: 0")
		assert.Contains(t, out, "Paused: 0")
		assert.Contains(t, out, "Errors: 0")
	})

	t.Run("with actions", func(t *testing.T) {
		s := &Summary{
			TotalTorrents: 5,
			Removed: []ActionResult{
				{RuleName: "cleanup", TorrentName: "Movie A", TorrentHash: "h1", Reason: "low ratio", ActionType: "remove"},
			},
			Paused: []ActionResult{
				{RuleName: "slowdown", TorrentName: "Movie B", TorrentHash: "h2", Reason: "idle", ActionType: "pause"},
			},
			Tagged: []ActionResult{
				{RuleName: "label", TorrentName: "Movie C", TorrentHash: "h3", Reason: "tagged with 'hd'", ActionType: "tag"},
			},
		}
		out := FormatSummary(s)
		assert.Contains(t, out, "Removed: 1")
		assert.Contains(t, out, "Paused: 1")
		assert.Contains(t, out, "Tagged: 1")
		assert.Contains(t, out, "• Movie A")
		assert.Contains(t, out, "• Movie B")
		assert.Contains(t, out, "• Movie C")
	})

	t.Run("with disk space", func(t *testing.T) {
		s := &Summary{
			TotalTorrents: 0,
			DiskSpace:     &DiskSpaceInfo{FreeBytes: 10737418240}, // 10 GB
		}
		out := FormatSummary(s)
		assert.Contains(t, out, "Disk")
		assert.Contains(t, out, "Free: 10.0 GB")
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
			Notified:      []ActionResult{{TorrentName: "test", ActionType: "notify_only"}},
		}
		out := FormatSummary(s)
		assert.Contains(t, out, "Notify: 1")
	})

	t.Run("with reclaimed bytes", func(t *testing.T) {
		s := &Summary{
			TotalTorrents:  5,
			Removed:        []ActionResult{{TorrentName: "big.torrent", ActionType: "remove"}},
			ReclaimedBytes: 5 * 1024 * 1024 * 1024,                 // 5 GB
			DiskSpace:      &DiskSpaceInfo{FreeBytes: 10737418240}, // 10 GB
		}
		out := FormatSummary(s)
		assert.Contains(t, out, "(5.0 GB)")
		assert.Contains(t, out, "Reclaimed: 5.0 GB")
	})

	t.Run("dry run footer", func(t *testing.T) {
		s := &Summary{
			TotalTorrents: 1,
			DryRun:        true,
		}
		out := FormatSummary(s)
		assert.Contains(t, out, "Dry run — no changes made")
	})

	t.Run("dry run no footer when false", func(t *testing.T) {
		s := &Summary{
			TotalTorrents: 1,
			DryRun:        false,
		}
		out := FormatSummary(s)
		assert.NotContains(t, out, "Dry run")
	})

	t.Run("truncates long torrent names to 60 chars", func(t *testing.T) {
		longName := "A Very Long Torrent Name That Goes On And On And Exceeds Sixty Characters Here"
		s := &Summary{
			TotalTorrents: 1,
			Removed: []ActionResult{
				{RuleName: "r1", TorrentName: longName, ActionType: "remove"},
			},
		}
		out := FormatSummary(s)
		assert.Contains(t, out, "• A Very Long Torrent")
		assert.Contains(t, out, "...")
		// Verify no line in the output exceeds 60 bytes
		for _, line := range strings.Split(out, "\n") {
			assert.LessOrEqual(t, len(line), 60, "line %q exceeds 60 bytes", line)
		}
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
	assert.True(t, strings.HasPrefix(out, "Activity"))
}

func TestGroupByRule(t *testing.T) {
	t.Run("empty summary", func(t *testing.T) {
		s := &Summary{}
		rules := s.GroupByRule()
		assert.Empty(t, rules)
	})

	t.Run("groups actions by rule name", func(t *testing.T) {
		s := &Summary{
			Removed: []ActionResult{
				{RuleName: "rule-a", TorrentName: "t1", ActionType: "remove"},
				{RuleName: "rule-b", TorrentName: "t2", ActionType: "remove"},
			},
			Paused: []ActionResult{
				{RuleName: "rule-a", TorrentName: "t3", ActionType: "pause"},
			},
		}
		rules := s.GroupByRule()
		assert.Len(t, rules, 2)

		// rule-a should have t1 (remove) then t3 (pause)
		var ruleA *RuleResult
		for i := range rules {
			if rules[i].Name == "rule-a" {
				ruleA = &rules[i]
				break
			}
		}
		require.NotNil(t, ruleA)
		assert.Equal(t, 2, len(ruleA.Actions))
		assert.Equal(t, "remove", ruleA.Actions[0].ActionType)
		assert.Equal(t, "pause", ruleA.Actions[1].ActionType)
	})

	t.Run("handles all action types", func(t *testing.T) {
		s := &Summary{
			Removed:  []ActionResult{{RuleName: "r", TorrentName: "a", ActionType: "remove"}},
			Paused:   []ActionResult{{RuleName: "r", TorrentName: "b", ActionType: "pause"}},
			Tagged:   []ActionResult{{RuleName: "r", TorrentName: "c", ActionType: "tag"}},
			Notified: []ActionResult{{RuleName: "r", TorrentName: "d", ActionType: "notify_only"}},
		}
		rules := s.GroupByRule()
		require.Len(t, rules, 1)
		assert.Equal(t, 4, len(rules[0].Actions))
	})
}

func TestRuleStatusIcon(t *testing.T) {
	t.Run("remove icon", func(t *testing.T) {
		actions := []ActionResult{{ActionType: "remove"}}
		assert.Equal(t, "✅", RuleStatusIcon(actions))
	})
	t.Run("pause icon", func(t *testing.T) {
		actions := []ActionResult{{ActionType: "pause"}}
		assert.Equal(t, "⏸️", RuleStatusIcon(actions))
	})
	t.Run("tag icon", func(t *testing.T) {
		actions := []ActionResult{{ActionType: "tag"}}
		assert.Equal(t, "🏷️", RuleStatusIcon(actions))
	})
	t.Run("notify icon", func(t *testing.T) {
		actions := []ActionResult{{ActionType: "notify_only"}}
		assert.Equal(t, "⚠️", RuleStatusIcon(actions))
	})
	t.Run("empty", func(t *testing.T) {
		assert.Equal(t, "➖", RuleStatusIcon(nil))
	})
}

func TestDominantActionType(t *testing.T) {
	t.Run("removed", func(t *testing.T) {
		actions := []ActionResult{{ActionType: "remove"}, {ActionType: "pause"}}
		assert.Equal(t, "removed", DominantActionType(actions))
	})
	t.Run("paused", func(t *testing.T) {
		actions := []ActionResult{{ActionType: "pause"}}
		assert.Equal(t, "paused", DominantActionType(actions))
	})
	t.Run("notified", func(t *testing.T) {
		actions := []ActionResult{{ActionType: "notify_only"}}
		assert.Equal(t, "notified", DominantActionType(actions))
	})
	t.Run("empty", func(t *testing.T) {
		assert.Equal(t, "no matches", DominantActionType(nil))
	})
}
