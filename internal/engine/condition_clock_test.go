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

// TestOperatorEpsilonBand verifies the consistent epsilon-band semantics: the
// band [cmp-eps, cmp+eps] is "approximately equal"; strict operators (gt/lt)
// require being outside the band on the correct side, and the inclusive
// operators (gte/lte) are their exact negations.
func TestOperatorEpsilonBand(t *testing.T) {
	const eps = 1e-9

	tests := []struct {
		name string
		op   string
		val  float64
		cmp  float64
		want bool
	}{
		// gt: strictly above the band
		{"gt-above-band", "gt", 1 + 10*eps, 1.0, true},
		{"gt-inside-upper-band", "gt", 1 + eps/2, 1.0, false},
		{"gt-at-threshold", "gt", 1, 1.0, false},
		{"gt-below", "gt", 1 - 10*eps, 1.0, false},

		// gte: at or above the lower band edge (¬gt)
		{"gte-inside-lower-band", "gte", 1 - eps/2, 1.0, true},
		{"gte-at-threshold", "gte", 1, 1.0, true},
		{"gte-above", "gte", 1 + 10*eps, 1.0, true},
		{"gte-well-below", "gte", 1 - 10*eps, 1.0, false},

		// lt: strictly below the band
		{"lt-well-below", "lt", 1 - 10*eps, 1.0, true},
		{"lt-inside-lower-band", "lt", 1 - eps/2, 1.0, false},
		{"lt-at-threshold", "lt", 1, 1.0, false},
		{"lt-above", "lt", 1 + 10*eps, 1.0, false},

		// lte: at or below the upper band edge (¬lt)
		{"lte-inside-upper-band", "lte", 1 + eps/2, 1.0, true},
		{"lte-at-threshold", "lte", 1, 1.0, true},
		{"lte-below", "lte", 1 - 10*eps, 1.0, true},
		{"lte-well-above", "lte", 1 + 10*eps, 1.0, false},

		// eq / neq: band membership
		{"eq-inside-band", "eq", 1 + eps/2, 1.0, true},
		{"eq-at-threshold", "eq", 1, 1.0, true},
		{"eq-outside-band", "eq", 1 + 10*eps, 1.0, false},
		{"neq-outside-band", "neq", 1 + 10*eps, 1.0, true},
		{"neq-inside-band", "neq", 1 - eps/2, 1.0, false},
		{"neq-at-threshold", "neq", 1, 1.0, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			node := &config.ConditionNode{Field: "ratio", Op: tc.op, Value: tc.cmp}
			ok, err := evaluateCondition(FakeClock{}, node, &qbittorrent.Torrent{Ratio: tc.val}, 0, 0)
			require.NoError(t, err)
			assert.Equal(t, tc.want, ok)
		})
	}
}

// TestOperatorInvariants checks the logical relationships between operators
// hold across values on both sides of the epsilon band.
func TestOperatorInvariants(t *testing.T) {
	const eps = 1e-9
	cmp := 2.5
	values := []float64{cmp - 100*eps, cmp - 10*eps, cmp - eps/2, cmp, cmp + eps/2, cmp + 10*eps, cmp + 100*eps}

	eval := func(op string, val float64) bool {
		node := &config.ConditionNode{Field: "ratio", Op: op, Value: cmp}
		ok, err := evaluateCondition(FakeClock{}, node, &qbittorrent.Torrent{Ratio: val}, 0, 0)
		require.NoError(t, err)
		return ok
	}

	for _, val := range values {
		gt, gte := eval("gt", val), eval("gte", val)
		lt, lte := eval("lt", val), eval("lte", val)
		eq, neq := eval("eq", val), eval("neq", val)

		assert.True(t, !gt || gte, "gt ⇒ gte at %v", val)
		assert.True(t, !lt || lte, "lt ⇒ lte at %v", val)
		assert.Equal(t, !gt, lte, "lte = ¬gt at %v", val)
		assert.Equal(t, !lt, gte, "gte = ¬lt at %v", val)
		assert.Equal(t, !eq, neq, "neq = ¬eq at %v", val)
	}
}

// TestNegativeAgesClampedToZero verifies that added_hours and
// last_activity_hours never go negative when qBittorrent reports a future
// timestamp (clock skew).
func TestNegativeAgesClampedToZero(t *testing.T) {
	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)
	clock := FakeClock{T: now}

	// Future AddedOn (clock skew): added_hours would be -5h, must clamp to 0.
	torrent := &qbittorrent.Torrent{AddedOn: now.Add(5 * time.Hour).Unix()}

	node := &config.ConditionNode{Field: "added_hours", Op: "eq", Value: float64(0)}
	ok, err := evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.True(t, ok, "future AddedOn should clamp added_hours to 0")

	node = &config.ConditionNode{Field: "added_hours", Op: "lt", Value: float64(1)}
	ok, err = evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.True(t, ok, "clamped added_hours (0) should be < 1")

	// Future LastActivity: last_activity_hours would be negative, must clamp to 0.
	torrent = &qbittorrent.Torrent{LastActivity: now.Add(2 * time.Hour).Unix()}

	node = &config.ConditionNode{Field: "last_activity_hours", Op: "eq", Value: float64(0)}
	ok, err = evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.True(t, ok, "future LastActivity should clamp last_activity_hours to 0")

	node = &config.ConditionNode{Field: "last_activity_hours", Op: "gt", Value: float64(0)}
	ok, err = evaluateCondition(clock, node, torrent, 0, 0)
	require.NoError(t, err)
	assert.False(t, ok, "clamped last_activity_hours (0) should not be > 0")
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
