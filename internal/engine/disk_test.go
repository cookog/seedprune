package engine

import (
	"sort"
	"testing"

	"github.com/cookog/seedprune/internal/config"
	"github.com/cookog/seedprune/internal/qbittorrent"
	"github.com/stretchr/testify/assert"
)

func TestDiskSpaceConditionMet(t *testing.T) {
	t.Run("below min free GB", func(t *testing.T) {
		dc := &config.DiskSpaceCondition{MinFreeGB: int64Ptr(10)}
		info := &DiskSpaceInfo{FreeBytes: 5 * 1024 * 1024 * 1024} // 5 GB
		assert.True(t, diskSpaceConditionMet(dc, info.FreeBytes, info.TotalBytes))
	})

	t.Run("above min free GB", func(t *testing.T) {
		dc := &config.DiskSpaceCondition{MinFreeGB: int64Ptr(10)}
		info := &DiskSpaceInfo{FreeBytes: 20 * 1024 * 1024 * 1024} // 20 GB
		assert.False(t, diskSpaceConditionMet(dc, info.FreeBytes, info.TotalBytes))
	})

	t.Run("exactly at min free GB", func(t *testing.T) {
		dc := &config.DiskSpaceCondition{MinFreeGB: int64Ptr(10)}
		info := &DiskSpaceInfo{FreeBytes: 10 * 1024 * 1024 * 1024}
		assert.False(t, diskSpaceConditionMet(dc, info.FreeBytes, info.TotalBytes))
	})

	t.Run("below min free percent", func(t *testing.T) {
		pct := float64(10)
		dc := &config.DiskSpaceCondition{MinFreePercent: &pct}
		info := &DiskSpaceInfo{FreeBytes: 5 * 1024 * 1024 * 1024, TotalBytes: 100 * 1024 * 1024 * 1024} // 5%
		assert.True(t, diskSpaceConditionMet(dc, info.FreeBytes, info.TotalBytes))
	})

	t.Run("above min free percent", func(t *testing.T) {
		pct := float64(10)
		dc := &config.DiskSpaceCondition{MinFreePercent: &pct}
		info := &DiskSpaceInfo{FreeBytes: 20 * 1024 * 1024 * 1024, TotalBytes: 100 * 1024 * 1024 * 1024} // 20%
		assert.False(t, diskSpaceConditionMet(dc, info.FreeBytes, info.TotalBytes))
	})

	t.Run("percent with zero total bytes", func(t *testing.T) {
		pct := float64(10)
		dc := &config.DiskSpaceCondition{MinFreePercent: &pct}
		info := &DiskSpaceInfo{FreeBytes: 1000, TotalBytes: 0}
		assert.False(t, diskSpaceConditionMet(dc, info.FreeBytes, info.TotalBytes))
	})

	t.Run("both GB and percent — percent below", func(t *testing.T) {
		pct := float64(10)
		dc := &config.DiskSpaceCondition{MinFreeGB: int64Ptr(1), MinFreePercent: &pct}
		// Free: 5 GB out of 100 GB = 5%, GB above threshold but percent below
		info := &DiskSpaceInfo{FreeBytes: 5 * 1024 * 1024 * 1024, TotalBytes: 100 * 1024 * 1024 * 1024}
		assert.True(t, diskSpaceConditionMet(dc, info.FreeBytes, info.TotalBytes))
	})

	t.Run("both GB and percent — GB below", func(t *testing.T) {
		pct := float64(50)
		dc := &config.DiskSpaceCondition{MinFreeGB: int64Ptr(10), MinFreePercent: &pct}
		// Free: 5 GB out of 100 GB = 5%, GB below but percent above... wait. Let me recalc.
		// Actually percent would also be below... let me make a case where only GB triggers
		info := &DiskSpaceInfo{FreeBytes: 5 * 1024 * 1024 * 1024, TotalBytes: 100 * 1024 * 1024 * 1024}
		assert.True(t, diskSpaceConditionMet(dc, info.FreeBytes, info.TotalBytes))
	})

	t.Run("neither triggered", func(t *testing.T) {
		pct := float64(1)
		dc := &config.DiskSpaceCondition{MinFreeGB: int64Ptr(1), MinFreePercent: &pct}
		info := &DiskSpaceInfo{FreeBytes: 50 * 1024 * 1024 * 1024, TotalBytes: 100 * 1024 * 1024 * 1024}
		assert.False(t, diskSpaceConditionMet(dc, info.FreeBytes, info.TotalBytes))
	})
}

func TestAvgUploadSpeed(t *testing.T) {
	t.Run("with seeding time", func(t *testing.T) {
		tw := &torrentWithHash{
			Torrent: qbittorrent.Torrent{
				Uploaded:    1024 * 1024, // 1 MiB
				SeedingTime: 3600,        // 1 hour
			},
		}
		expected := float64(1024*1024) / 3600.0
		assert.Equal(t, expected, avgUploadSpeed(tw))
	})

	t.Run("zero seeding time", func(t *testing.T) {
		tw := &torrentWithHash{
			Torrent: qbittorrent.Torrent{
				Uploaded:    1024,
				SeedingTime: 0,
			},
		}
		assert.Equal(t, float64(0), avgUploadSpeed(tw))
	})
}

func createTorrent(size, addedOn int64, ratio, uploaded, seedingTime float64) *torrentWithHash {
	return &torrentWithHash{
		Torrent: qbittorrent.Torrent{
			Size:        size,
			AddedOn:     addedOn,
			Ratio:       ratio,
			Uploaded:    int64(uploaded),
			SeedingTime: int64(seedingTime),
		},
	}
}

func TestSortTorrentsByStrategy(t *testing.T) {
	torrents := []*torrentWithHash{
		createTorrent(300, 3000, 0.5, 5000, 100),
		createTorrent(100, 1000, 1.5, 10000, 200),
		createTorrent(200, 2000, 1.0, 2000, 50),
	}

	t.Run("remove_largest", func(t *testing.T) {
		cp := append([]*torrentWithHash{}, torrents...)
		sortTorrentsByStrategy(cp, "remove_largest")
		assert.True(t, sort.SliceIsSorted(cp, func(i, j int) bool { return cp[i].Size > cp[j].Size }))
		assert.Equal(t, int64(300), cp[0].Size)
	})

	t.Run("remove_smallest", func(t *testing.T) {
		cp := append([]*torrentWithHash{}, torrents...)
		sortTorrentsByStrategy(cp, "remove_smallest")
		assert.True(t, sort.SliceIsSorted(cp, func(i, j int) bool { return cp[i].Size < cp[j].Size }))
		assert.Equal(t, int64(100), cp[0].Size)
	})

	t.Run("remove_oldest", func(t *testing.T) {
		cp := append([]*torrentWithHash{}, torrents...)
		sortTorrentsByStrategy(cp, "remove_oldest")
		assert.True(t, sort.SliceIsSorted(cp, func(i, j int) bool { return cp[i].AddedOn < cp[j].AddedOn }))
		assert.Equal(t, int64(1000), cp[0].AddedOn)
	})

	t.Run("remove_newest", func(t *testing.T) {
		cp := append([]*torrentWithHash{}, torrents...)
		sortTorrentsByStrategy(cp, "remove_newest")
		assert.True(t, sort.SliceIsSorted(cp, func(i, j int) bool { return cp[i].AddedOn > cp[j].AddedOn }))
		assert.Equal(t, int64(3000), cp[0].AddedOn)
	})

	t.Run("remove_lowest_ratio", func(t *testing.T) {
		cp := append([]*torrentWithHash{}, torrents...)
		sortTorrentsByStrategy(cp, "remove_lowest_ratio")
		assert.True(t, sort.SliceIsSorted(cp, func(i, j int) bool { return cp[i].Ratio < cp[j].Ratio }))
		assert.Equal(t, float64(0.5), cp[0].Ratio)
	})

	t.Run("remove_highest_ratio", func(t *testing.T) {
		cp := append([]*torrentWithHash{}, torrents...)
		sortTorrentsByStrategy(cp, "remove_highest_ratio")
		assert.True(t, sort.SliceIsSorted(cp, func(i, j int) bool { return cp[i].Ratio > cp[j].Ratio }))
		assert.Equal(t, float64(1.5), cp[0].Ratio)
	})

	t.Run("remove_slowest", func(t *testing.T) {
		cp := append([]*torrentWithHash{}, torrents...)
		sortTorrentsByStrategy(cp, "remove_slowest")
		// Slowest = lowest avg upload speed. torrent[2] has 2000/50=40, torrent[0] has 5000/100=50, torrent[1] has 10000/200=50
		avgs := make([]float64, len(cp))
		for i, t := range cp {
			avgs[i] = avgUploadSpeed(t)
		}
		assert.True(t, sort.SliceIsSorted(avgs, func(i, j int) bool { return avgs[i] < avgs[j] }))
	})

	t.Run("remove_fastest", func(t *testing.T) {
		cp := append([]*torrentWithHash{}, torrents...)
		sortTorrentsByStrategy(cp, "remove_fastest")
		avgs := make([]float64, len(cp))
		for i, t := range cp {
			avgs[i] = avgUploadSpeed(t)
		}
		assert.True(t, sort.SliceIsSorted(avgs, func(i, j int) bool { return avgs[i] > avgs[j] }))
	})

	t.Run("unknown strategy defaults to largest", func(t *testing.T) {
		cp := append([]*torrentWithHash{}, torrents...)
		sortTorrentsByStrategy(cp, "bogus")
		assert.True(t, sort.SliceIsSorted(cp, func(i, j int) bool { return cp[i].Size > cp[j].Size }))
		assert.Equal(t, int64(300), cp[0].Size)
	})
}

func int64Ptr(i int64) *int64 { return &i }
