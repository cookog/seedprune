package engine

import (
	"testing"
	"time"

	"github.com/cookog/seedprune/internal/config"
	"github.com/cookog/seedprune/internal/qbittorrent"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAddedHoursWithClock(t *testing.T) {
	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)
	clock := FakeClock{T: now}

	torrent := &qbittorrent.Torrent{
		AddedOn: now.Add(-100 * time.Hour).Unix(),
	}

	node := &config.ConditionNode{Field: "added_hours", Op: "gt", Value: float64(50)}
	ok, err := evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.True(t, ok, "100 hours should be > 50")

	node = &config.ConditionNode{Field: "added_hours", Op: "lt", Value: float64(150)}
	ok, err = evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.True(t, ok, "100 hours should be < 150")

	node = &config.ConditionNode{Field: "added_hours", Op: "gt", Value: float64(200)}
	ok, err = evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.False(t, ok, "100 hours should not be > 200")
}

func TestAddedHoursWithDifferentClockTimes(t *testing.T) {
	torrent := &qbittorrent.Torrent{
		AddedOn: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix(),
	}

	// One day later: added_hours = 24
	clock := FakeClock{T: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)}

	node := &config.ConditionNode{Field: "added_hours", Op: "gte", Value: float64(24)}
	ok, err := evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.True(t, ok)

	// 10 days later: added_hours = 240
	clock.T = time.Date(2024, 1, 11, 0, 0, 0, 0, time.UTC)

	node = &config.ConditionNode{Field: "added_hours", Op: "gt", Value: float64(200)}
	ok, err = evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestConditionTreeWithClock(t *testing.T) {
	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)
	clock := FakeClock{T: now}

	torrent := &qbittorrent.Torrent{
		Ratio:   3.0,
		AddedOn: now.Add(-200 * time.Hour).Unix(),
	}

	// AND: ratio > 2 AND added_hours > 100
	node := &config.ConditionNode{
		All: []config.ConditionNode{
			{Field: "ratio", Op: "gt", Value: float64(2)},
			{Field: "added_hours", Op: "gt", Value: float64(100)},
		},
	}

	ok, err := evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.True(t, ok)

	// AND: ratio > 2 AND added_hours > 500 (should fail)
	node = &config.ConditionNode{
		All: []config.ConditionNode{
			{Field: "ratio", Op: "gt", Value: float64(2)},
			{Field: "added_hours", Op: "gt", Value: float64(500)},
		},
	}

	ok, err = evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestTimeIndependentFieldsDontCrash(t *testing.T) {
	// Verify that all non-added_hours fields work correctly with the clock
	// even though they don't use the clock value.
	clock := FakeClock{T: time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)}

	tests := []struct {
		name    string
		field   string
		op      string
		value   interface{}
		torrent qbittorrent.Torrent
	}{
		{"ratio-gt", "ratio", "gt", 1.0, qbittorrent.Torrent{Ratio: 3.0}},
		{"ratio-lt", "ratio", "lt", 1.0, qbittorrent.Torrent{Ratio: 3.0}},
		{"seeding_time-gt", "seeding_time_hours", "gt", 1.0, qbittorrent.Torrent{SeedingTime: 7200}},
		{"size_gb-gt", "size_gb", "gt", 1.0, qbittorrent.Torrent{Size: 2 * 1024 * 1024 * 1024}},
		{"uploaded_gb-lt", "uploaded_gb", "lt", 10.0, qbittorrent.Torrent{Uploaded: 5 * 1024 * 1024 * 1024}},
		{"upload_speed-gt", "upload_speed_kbps", "gt", 100.0, qbittorrent.Torrent{UpSpeed: 200 * 1024}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			node := &config.ConditionNode{Field: tc.field, Op: tc.op, Value: tc.value}
			_, err := evaluateCondition(clock, node, &tc.torrent, 0, 0)
			assert.NoError(t, err)
		})
	}
}

func TestDiskSpaceConditionWithClock(t *testing.T) {
	clock := FakeClock{T: time.Now()}

	// DiskSpace condition: free space below 10 GB, disk is 100 GB total, 5 GB free
	node := &config.ConditionNode{
		DiskSpace: &config.DiskSpaceCondition{MinFreeGB: int64Ptr(10)},
	}

	ok, err := evaluateCondition(clock, node, nil, 5*1024*1024*1024, 100*1024*1024*1024)
	require.NoError(t, err)
	assert.True(t, ok)

	// 15 GB free — above 10 GB threshold
	ok, err = evaluateCondition(clock, node, nil, 15*1024*1024*1024, 100*1024*1024*1024)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestNotConditionWithClock(t *testing.T) {
	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)
	clock := FakeClock{T: now}

	torrent := &qbittorrent.Torrent{
		AddedOn: now.Add(-50 * time.Hour).Unix(),
	}

	node := &config.ConditionNode{
		Not: &config.ConditionNode{Field: "added_hours", Op: "gt", Value: float64(100)},
	}

	// added_hours = 50, so "gt 100" is false, NOT makes it true
	ok, err := evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.True(t, ok)
}
