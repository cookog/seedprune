package engine

import (
	"fmt"
	"math"
	"strings"

	"github.com/cookog/seedprune/internal/config"
	"github.com/cookog/seedprune/internal/qbittorrent"
)

// evaluateCondition uses the provided clock for time-dependent comparisons.
func evaluateCondition(clock Clock, node *config.ConditionNode, t *qbittorrent.Torrent, diskSpace int64, totalDisk int64) (bool, error) {
	// Logical combinators
	if len(node.All) > 0 {
		for _, child := range node.All {
			ok, err := evaluateCondition(clock, &child, t, diskSpace, totalDisk)
			if err != nil {
				return false, err
			}
			if !ok {
				return false, nil
			}
		}
		return true, nil
	}
	if len(node.Any) > 0 {
		for _, child := range node.Any {
			ok, err := evaluateCondition(clock, &child, t, diskSpace, totalDisk)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	}
	if node.Not != nil {
		ok, err := evaluateCondition(clock, node.Not, t, diskSpace, totalDisk)
		if err != nil {
			return false, err
		}
		return !ok, nil
	}

	// Disk space condition (evaluated against free space, not per-torrent)
	if node.DiskSpace != nil {
		return diskSpaceConditionMet(node.DiskSpace, diskSpace, totalDisk), nil
	}

	// Leaf condition: compare a torrent field
	if node.Field == "" {
		return false, fmt.Errorf("condition has no field set")
	}
	return compareField(clock, node.Field, node.Op, node.Value, t)
}

// compareField uses the provided clock for time-dependent comparisons.
func compareField(clock Clock, field, op string, rawValue interface{}, t *qbittorrent.Torrent) (bool, error) {
	nowUnix := clock.Now().Unix()

	getFieldValue := func() (float64, error) {
		switch field {
		case "ratio":
			return t.Ratio, nil
		case "seeding_time_hours":
			return float64(t.SeedingTime) / 3600.0, nil
		case "time_active_hours":
			return float64(t.TimeActive) / 3600.0, nil
		case "added_hours":
			hours := float64(nowUnix-t.AddedOn) / 3600.0
			if hours < 0 {
				hours = 0 // qBittorrent can report 0 or a future timestamp (clock skew)
			}
			return hours, nil
		case "size_gb":
			return float64(t.Size) / (1024 * 1024 * 1024), nil
		case "uploaded_gb":
			return float64(t.Uploaded) / (1024 * 1024 * 1024), nil
		case "downloaded_gb":
			return float64(t.Downloaded) / (1024 * 1024 * 1024), nil
		case "upload_speed_kbps":
			return float64(t.UpSpeed) / 1024.0, nil
		case "download_speed_kbps":
			return float64(t.DlSpeed) / 1024.0, nil
		case "avg_upload_speed_kbps":
			if t.SeedingTime > 0 {
				return float64(t.Uploaded) / float64(t.SeedingTime) / 1024.0, nil
			}
			return 0, nil
		case "avg_download_speed_kbps":
			if t.TimeActive > 0 {
				return float64(t.Downloaded) / float64(t.TimeActive) / 1024.0, nil
			}
			return 0, nil
		case "progress":
			return t.Progress * 100.0, nil // as percentage
		case "num_seeds":
			return float64(t.NumSeeds), nil
		case "num_leechs":
			return float64(t.NumLeechs), nil
		case "num_complete":
			return float64(t.NumComplete), nil
		case "num_incomplete":
			return float64(t.NumIncomplete), nil
		case "last_activity_hours":
			hours := float64(nowUnix-t.LastActivity) / 3600.0
			if hours < 0 {
				hours = 0 // qBittorrent can report 0 or a future timestamp (clock skew)
			}
			return hours, nil
		default:
			return 0, fmt.Errorf("unknown field: %s", field)
		}
	}

	val, err := getFieldValue()
	if err != nil {
		return false, err
	}

	cmpVal, err := toFloat64(rawValue)
	if err != nil {
		return false, fmt.Errorf("converting value for field %s: %w", field, err)
	}

	// All operators share one epsilon band around the threshold so that float
	// imprecision can't flip a comparison. The band [cmp-eps, cmp+eps] is the
	// "approximately equal" region: eq/neq test membership in it, the strict
	// operators (gt/lt) require being *outside* it on the correct side, and the
	// inclusive ones (gte/lte) are their exact negations. This keeps the logical
	// invariants intact: gt ⇒ gte, lt ⇒ lte, lte = ¬gt, gte = ¬lt.
	const eps = 1e-9
	switch op {
	case "gt":
		return val > cmpVal+eps, nil
	case "gte":
		return val >= cmpVal-eps, nil
	case "lt":
		return val < cmpVal-eps, nil
	case "lte":
		return val <= cmpVal+eps, nil
	case "eq":
		return math.Abs(val-cmpVal) < eps, nil
	case "neq":
		return math.Abs(val-cmpVal) >= eps, nil
	default:
		return false, fmt.Errorf("unknown operator: %s", op)
	}
}

func toFloat64(v interface{}) (float64, error) {
	switch n := v.(type) {
	case float64:
		return n, nil
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	default:
		return 0, fmt.Errorf("unsupported value type: %T", v)
	}
}

// filterMatches checks whether a torrent matches the rule's filters.
func filterMatches(filters *config.RuleFilters, t *qbittorrent.Torrent) bool {
	if filters == nil {
		return true
	}

	// Categories
	if len(filters.Categories) > 0 {
		if !stringInList(t.Category, filters.Categories) {
			return false
		}
	}
	if len(filters.ExcludedCategories) > 0 {
		if stringInList(t.Category, filters.ExcludedCategories) {
			return false
		}
	}

	// Trackers — case-insensitive substring match against the full tracker URL
	if len(filters.Trackers) > 0 {
		if !trackerMatches(t.Tracker, filters.Trackers) {
			return false
		}
	}
	if len(filters.ExcludedTrackers) > 0 {
		if trackerMatches(t.Tracker, filters.ExcludedTrackers) {
			return false
		}
	}

	// Status
	if len(filters.Status) > 0 {
		if !stringInList(t.State, filters.Status) {
			return false
		}
	}
	if len(filters.ExcludedStatus) > 0 {
		if stringInList(t.State, filters.ExcludedStatus) {
			return false
		}
	}

	// Tags — torrent tags are comma-separated
	tagList := strings.Split(t.Tags, ",")
	for i := range tagList {
		tagList[i] = strings.TrimSpace(tagList[i])
	}
	if len(filters.Tags) > 0 {
		if !anyStringInList(tagList, filters.Tags) {
			return false
		}
	}
	if len(filters.ExcludedTags) > 0 {
		if anyStringInList(tagList, filters.ExcludedTags) {
			return false
		}
	}

	return true
}

func stringInList(s string, list []string) bool {
	for _, item := range list {
		if strings.EqualFold(s, item) {
			return true
		}
	}
	return false
}

func anyStringInList(items, list []string) bool {
	for _, item := range items {
		if stringInList(item, list) {
			return true
		}
	}
	return false
}

func trackerMatches(trackerURL string, patterns []string) bool {
	for _, pattern := range patterns {
		// Case-insensitive substring match against the full tracker URL
		if strings.Contains(strings.ToLower(trackerURL), strings.ToLower(pattern)) {
			return true
		}
	}
	return false
}
