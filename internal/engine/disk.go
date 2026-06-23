package engine

import (
	"fmt"
	"sort"
	"syscall"

	"github.com/cookog/seedprune/internal/config"
)

// DiskSpaceInfo holds information about disk space.
type DiskSpaceInfo struct {
	Path       string
	FreeBytes  int64
	TotalBytes int64
}

// DiskChecker checks free disk space at a path.
type DiskChecker interface {
	CheckDiskSpace(path string) (*DiskSpaceInfo, error)
}

// RealDiskChecker is the production implementation using syscall.Statfs.
type RealDiskChecker struct{}

// CheckDiskSpace checks free disk space at the given path.
func (RealDiskChecker) CheckDiskSpace(path string) (*DiskSpaceInfo, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return nil, fmt.Errorf("statfs %s: %w", path, err)
	}
	freeBytes := int64(stat.Bavail) * stat.Bsize
	totalBytes := int64(stat.Blocks) * stat.Bsize
	return &DiskSpaceInfo{
		Path:       path,
		FreeBytes:  freeBytes,
		TotalBytes: totalBytes,
	}, nil
}

// diskSpaceConditionMet returns true if the disk space condition triggers.
// This is the canonical implementation used by both the condition evaluator
// and the strategy-trigger path. When both MinFreeGB and MinFreePercent are
// set, the condition triggers if EITHER threshold is crossed (OR semantics).
func diskSpaceConditionMet(dc *config.DiskSpaceCondition, freeBytes, totalBytes int64) bool {
	if dc.MinFreePercent != nil && totalBytes > 0 {
		freePercent := float64(freeBytes) / float64(totalBytes) * 100.0
		if freePercent < *dc.MinFreePercent {
			return true
		}
	}
	if dc.MinFreeGB != nil {
		minBytes := *dc.MinFreeGB * 1024 * 1024 * 1024
		if freeBytes < minBytes {
			return true
		}
	}
	return false
}

// sortTorrentsByStrategy sorts torrents according to the removal strategy.
// Strategies: remove_largest, remove_smallest, remove_oldest, remove_newest,
// remove_lowest_ratio, remove_highest_ratio, remove_slowest, remove_fastest
func sortTorrentsByStrategy(torrents []*torrentWithHash, strategy string) {
	switch strategy {
	case "remove_largest":
		sort.Slice(torrents, func(i, j int) bool { return torrents[i].Size > torrents[j].Size })
	case "remove_smallest":
		sort.Slice(torrents, func(i, j int) bool { return torrents[i].Size < torrents[j].Size })
	case "remove_oldest":
		sort.Slice(torrents, func(i, j int) bool { return torrents[i].AddedOn < torrents[j].AddedOn })
	case "remove_newest":
		sort.Slice(torrents, func(i, j int) bool { return torrents[i].AddedOn > torrents[j].AddedOn })
	case "remove_lowest_ratio":
		sort.Slice(torrents, func(i, j int) bool { return torrents[i].Ratio < torrents[j].Ratio })
	case "remove_highest_ratio":
		sort.Slice(torrents, func(i, j int) bool { return torrents[i].Ratio > torrents[j].Ratio })
	case "remove_slowest":
		// Slowest average upload speed
		sort.Slice(torrents, func(i, j int) bool {
			avgI := avgUploadSpeed(torrents[i])
			avgJ := avgUploadSpeed(torrents[j])
			return avgI < avgJ
		})
	case "remove_fastest":
		sort.Slice(torrents, func(i, j int) bool {
			avgI := avgUploadSpeed(torrents[i])
			avgJ := avgUploadSpeed(torrents[j])
			return avgI > avgJ
		})
	default:
		// Default: remove largest first
		sort.Slice(torrents, func(i, j int) bool { return torrents[i].Size > torrents[j].Size })
	}
}

func avgUploadSpeed(t *torrentWithHash) float64 {
	if t.SeedingTime > 0 {
		return float64(t.Uploaded) / float64(t.SeedingTime)
	}
	return 0
}
