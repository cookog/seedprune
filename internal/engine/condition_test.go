package engine

import (
	"testing"

	"github.com/cookog/seedprune/internal/config"
	"github.com/cookog/seedprune/internal/qbittorrent"
	"github.com/stretchr/testify/assert"
)

func TestToFloat64(t *testing.T) {
	tests := []struct {
		name      string
		input     interface{}
		expect    float64
		expectErr bool
	}{
		{"float64", float64(3.14), 3.14, false},
		{"int", int(42), 42.0, false},
		{"int64", int64(99), 99.0, false},
		{"zero float", float64(0), 0.0, false},
		{"negative int", int(-5), -5.0, false},
		{"string fails", "hello", 0, true},
		{"bool fails", true, 0, true},
		{"nil fails", nil, 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			val, err := toFloat64(tt.input)
			if tt.expectErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expect, val)
			}
		})
	}
}

func TestStringInList(t *testing.T) {
	list := []string{"apple", "Banana", "cherry"}

	tests := []struct {
		name   string
		s      string
		list   []string
		expect bool
	}{
		{"found exact", "apple", list, true},
		{"found case insensitive", "BANANA", list, true},
		{"not found", "grape", list, false},
		{"empty list", "apple", []string{}, false},
		{"empty string", "", list, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expect, stringInList(tt.s, tt.list))
		})
	}
}

func TestAnyStringInList(t *testing.T) {
	list := []string{"a", "b", "c"}

	tests := []struct {
		name   string
		items  []string
		list   []string
		expect bool
	}{
		{"one matches", []string{"x", "b", "y"}, list, true},
		{"none match", []string{"x", "y", "z"}, list, false},
		{"empty items", []string{}, list, false},
		{"empty list", []string{"a", "b"}, []string{}, false},
		{"both empty", []string{}, []string{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expect, anyStringInList(tt.items, tt.list))
		})
	}
}

func TestTrackerMatches(t *testing.T) {
	url := "https://tracker.example.com:443/announce"

	tests := []struct {
		name     string
		url      string
		patterns []string
		expect   bool
	}{
		{"exact hostname", url, []string{"tracker.example.com"}, true},
		{"substring match", url, []string{"example"}, true},
		{"case insensitive", url, []string{"TRACKER.EXAMPLE.COM"}, true},
		{"no match", url, []string{"other.tracker.org"}, false},
		{"empty patterns", url, []string{}, false},
		{"empty url", "", []string{"example"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expect, trackerMatches(tt.url, tt.patterns))
		})
	}
}

func TestFilterMatches(t *testing.T) {
	torrent := &qbittorrent.Torrent{
		Name:     "Test Movie",
		Category: "movies",
		State:    "seeding",
		Tracker:  "https://tracker.example.com/announce",
		Tags:     "hd, action",
	}

	t.Run("nil filters matches all", func(t *testing.T) {
		assert.True(t, filterMatches(nil, torrent))
	})

	t.Run("category include match", func(t *testing.T) {
		f := &config.RuleFilters{Categories: []string{"movies"}}
		assert.True(t, filterMatches(f, torrent))
	})

	t.Run("category include no match", func(t *testing.T) {
		f := &config.RuleFilters{Categories: []string{"tv"}}
		assert.False(t, filterMatches(f, torrent))
	})

	t.Run("category exclude match", func(t *testing.T) {
		f := &config.RuleFilters{ExcludedCategories: []string{"movies"}}
		assert.False(t, filterMatches(f, torrent))
	})

	t.Run("category exclude no match", func(t *testing.T) {
		f := &config.RuleFilters{ExcludedCategories: []string{"tv"}}
		assert.True(t, filterMatches(f, torrent))
	})

	t.Run("tracker include match", func(t *testing.T) {
		f := &config.RuleFilters{Trackers: []string{"example.com"}}
		assert.True(t, filterMatches(f, torrent))
	})

	t.Run("tracker include no match", func(t *testing.T) {
		f := &config.RuleFilters{Trackers: []string{"other.com"}}
		assert.False(t, filterMatches(f, torrent))
	})

	t.Run("tracker exclude match", func(t *testing.T) {
		f := &config.RuleFilters{ExcludedTrackers: []string{"example.com"}}
		assert.False(t, filterMatches(f, torrent))
	})

	t.Run("status include match", func(t *testing.T) {
		f := &config.RuleFilters{Status: []string{"seeding"}}
		assert.True(t, filterMatches(f, torrent))
	})

	t.Run("status include no match", func(t *testing.T) {
		f := &config.RuleFilters{Status: []string{"paused"}}
		assert.False(t, filterMatches(f, torrent))
	})

	t.Run("status exclude match", func(t *testing.T) {
		f := &config.RuleFilters{ExcludedStatus: []string{"seeding"}}
		assert.False(t, filterMatches(f, torrent))
	})

	t.Run("tag include match", func(t *testing.T) {
		f := &config.RuleFilters{Tags: []string{"hd"}}
		assert.True(t, filterMatches(f, torrent))
	})

	t.Run("tag include no match", func(t *testing.T) {
		f := &config.RuleFilters{Tags: []string{"drama"}}
		assert.False(t, filterMatches(f, torrent))
	})

	t.Run("tag exclude match", func(t *testing.T) {
		f := &config.RuleFilters{ExcludedTags: []string{"hd"}}
		assert.False(t, filterMatches(f, torrent))
	})

	t.Run("combined filters all match", func(t *testing.T) {
		f := &config.RuleFilters{
			Categories: []string{"movies"},
			Status:     []string{"seeding"},
			Tags:       []string{"action"},
		}
		assert.True(t, filterMatches(f, torrent))
	})

	t.Run("combined filters one fails", func(t *testing.T) {
		f := &config.RuleFilters{
			Categories: []string{"movies"},
			Status:     []string{"paused"},
		}
		assert.False(t, filterMatches(f, torrent))
	})

	t.Run("empty tags on torrent", func(t *testing.T) {
		t2 := &qbittorrent.Torrent{Name: "test", Tags: ""}
		f := &config.RuleFilters{Tags: []string{"hd"}}
		assert.False(t, filterMatches(f, t2))
	})
}
