package engine

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/cookog/seedprune/internal/config"
	"github.com/cookog/seedprune/internal/qbittorrent"
)

// Summary holds the result of a single execution run.
type Summary struct {
	TotalTorrents  int
	Removed        []ActionResult
	Paused         []ActionResult
	Tagged         []ActionResult
	Notified       []ActionResult
	Errors         []string
	DiskSpace      *DiskSpaceInfo
	ReclaimedBytes int64 // bytes reclaimed by removals this run
	DryRun         bool
}

// ActionResult describes an action taken on a torrent.
type ActionResult struct {
	RuleName    string
	TorrentName string
	TorrentHash string
	Reason      string
	DeleteData  bool   // only meaningful for "remove" actions
	ActionType  string // "remove", "pause", "tag", or "notify_only"
	Tag         string // tag value for "tag" actions, resolved when the result is built
}

// Runner is the interface for executing a rule evaluation cycle.
// Engine satisfies this interface; the scheduler depends on it for testability.
type Runner interface {
	Run(ctx context.Context) (*Summary, error)
}

// Engine is the main rule evaluation and action execution engine.
type Engine struct {
	client      qbittorrent.TorrentClient
	cfg         *config.Config
	dryRun      bool
	logger      *log.Logger
	clock       Clock
	diskChecker DiskChecker
}

// NewEngine creates a new rule engine.
func NewEngine(client qbittorrent.TorrentClient, cfg *config.Config, dryRun bool, logger *log.Logger) *Engine {
	return &Engine{
		client:      client,
		cfg:         cfg,
		dryRun:      dryRun,
		logger:      logger,
		clock:       RealClock{},
		diskChecker: RealDiskChecker{},
	}
}

// SetClock sets the clock used for time-dependent condition evaluation.
// Exported for test injection.
func (e *Engine) SetClock(c Clock) { e.clock = c }

// SetDiskChecker sets the disk checker used for local disk space checks.
// Exported for test injection.
func (e *Engine) SetDiskChecker(d DiskChecker) { e.diskChecker = d }

// Run executes one full check cycle: fetch, evaluate, act.
func (e *Engine) Run(ctx context.Context) (*Summary, error) {
	summary := &Summary{DryRun: e.dryRun}

	// Fetch torrents
	torrents, err := e.client.GetTorrents("all")
	if err != nil {
		return nil, fmt.Errorf("fetching torrents: %w", err)
	}
	summary.TotalTorrents = len(torrents)

	e.logger.Printf("Fetched %d torrents from qBittorrent", len(torrents))

	// Wrap with hash and action tracking
	tList := make([]torrentWithHash, 0, len(torrents))
	for _, t := range torrents {
		tList = append(tList, torrentWithHash{Torrent: t})
	}

	// Fetch server state (disk space)
	serverState, err := e.client.GetServerState()
	if err != nil {
		e.logger.Printf("WARNING: Failed to get server state: %v", err)
	} else {
		summary.DiskSpace = &DiskSpaceInfo{
			FreeBytes: serverState.FreeSpaceOnDisk,
		}
	}

	// Evaluate each rule in order
	for ruleIdx := range e.cfg.Rules {
		rule := &e.cfg.Rules[ruleIdx]
		if rule.Enabled != nil && !*rule.Enabled {
			continue
		}

		e.logger.Printf("Evaluating rule: %s", rule.Name)

		// Apply filters
		var candidates []*torrentWithHash
		for i := range tList {
			if !tList[i].alreadyActed && filterMatches(rule.Filters, &tList[i].Torrent) {
				candidates = append(candidates, &tList[i])
			}
		}
		e.logger.Printf("  Rule '%s': %d torrents after filtering", rule.Name, len(candidates))

		if len(candidates) == 0 {
			continue
		}

		// Resolve the canonical disk space source for this rule's disk_space
		// condition, if any, before evaluating anything. A condition with an
		// explicit path always uses local statfs (valid even when seedprune
		// runs on a different host than qBittorrent); otherwise it uses
		// qBittorrent's server state. The same values feed both the condition
		// evaluation and the strategy gate below so they can never disagree.
		// When the required disk info is unavailable the rule is skipped
		// (fail closed) rather than evaluated against 0 bytes free, which
		// would otherwise make min_free_gb conditions trigger on a transient
		// API failure.
		var dc *config.DiskSpaceCondition
		if rule.Condition != nil {
			dc = findDiskSpaceCondition(rule.Condition)
		}
		freeBytes := int64(0)
		totalBytes := int64(0)
		if summary.DiskSpace != nil {
			freeBytes = summary.DiskSpace.FreeBytes
			totalBytes = summary.DiskSpace.TotalBytes
		}
		if dc != nil {
			if dc.Path != "" {
				info, err := e.diskChecker.CheckDiskSpace(dc.Path)
				if err != nil {
					errStr := fmt.Sprintf("rule '%s': cannot check disk space at %s: %v", rule.Name, dc.Path, err)
					summary.Errors = append(summary.Errors, errStr)
					e.logger.Printf("WARNING: %s — skipping rule", errStr)
					continue
				}
				freeBytes = info.FreeBytes
				totalBytes = info.TotalBytes
			} else if summary.DiskSpace == nil {
				errStr := fmt.Sprintf("rule '%s': disk space unavailable (qBittorrent server state failed), skipping rule", rule.Name)
				summary.Errors = append(summary.Errors, errStr)
				e.logger.Printf("WARNING: %s", errStr)
				continue
			}
		}

		// Evaluate conditions
		var matches []*torrentWithHash

		if rule.Condition != nil {
			for _, c := range candidates {
				ok, err := evaluateCondition(e.clock, rule.Condition, &c.Torrent, freeBytes, totalBytes)
				if err != nil {
					errStr := fmt.Sprintf("rule '%s' on '%s': %v", rule.Name, c.Name, err)
					summary.Errors = append(summary.Errors, errStr)
					e.logger.Printf("ERROR: %s", errStr)
					continue
				}
				if ok {
					matches = append(matches, c)
				}
			}
		} else {
			// No condition means match all filtered torrents
			matches = candidates
		}

		// Apply disk space strategy if present. Uses the same resolved disk
		// values as the condition evaluation above.
		if strategy := rule.Strategy; strategy != "" && dc != nil {
			if diskSpaceConditionMet(dc, freeBytes, totalBytes) {
				sortTorrentsByStrategy(matches, strategy)
			} else {
				// Disk space condition not met, skip this rule's removal
				e.logger.Printf("  Rule '%s': disk space condition not met, skipping", rule.Name)
				continue
			}
		}

		// Execute actions
		for _, m := range matches {
			result := ActionResult{
				RuleName:    rule.Name,
				TorrentName: m.Name,
				TorrentHash: m.Hash,
				Reason:      fmt.Sprintf("matched rule '%s'", rule.Name),
			}

			switch rule.Action.Type {
			case "remove":
				result.ActionType = "remove"
				result.DeleteData = deleteDataOrDefault(rule.Action.DeleteData)
				summary.Removed = append(summary.Removed, result)
				summary.ReclaimedBytes += m.Size
			case "pause":
				result.ActionType = "pause"
				summary.Paused = append(summary.Paused, result)
			case "tag":
				result.ActionType = "tag"
				result.Tag = rule.Action.TagWith
				result.Reason = fmt.Sprintf("tagged with '%s' by rule '%s'", rule.Action.TagWith, rule.Name)
				summary.Tagged = append(summary.Tagged, result)
			case "notify_only":
				result.ActionType = "notify_only"
				summary.Notified = append(summary.Notified, result)
			}

			m.alreadyActed = true
		}
	}

	// Perform actions (unless dry-run). Failures are recorded in
	// summary.Errors by executeActions itself and never abort the run.
	if !e.dryRun {
		e.executeActions(summary)
	} else {
		e.logger.Printf("DRY RUN — no actions will be taken")
	}

	return summary, nil
}

// executeActions performs the actual API calls for each action.
// Each failed group appends its own entry to s.Errors and the remaining
// groups still run, so one bad API call can't silently skip the pause/tag
// work that follows it (and notifications report what actually happened).
func (e *Engine) executeActions(s *Summary) {
	// Remove — split into two groups based on per-result DeleteData
	if len(s.Removed) > 0 {
		var deleteYes, deleteNo []string
		for _, r := range s.Removed {
			if r.DeleteData {
				deleteYes = append(deleteYes, r.TorrentHash)
			} else {
				deleteNo = append(deleteNo, r.TorrentHash)
			}
		}
		for _, group := range []struct {
			hashes     []string
			deleteData bool
		}{
			{deleteYes, true},
			{deleteNo, false},
		} {
			if len(group.hashes) == 0 {
				continue
			}
			e.logger.Printf("Removing %d torrents (delete_data=%v)...", len(group.hashes), group.deleteData)
			for _, h := range group.hashes {
				e.logger.Printf("  %s", h)
			}
			if err := e.client.DeleteTorrents(group.hashes, group.deleteData); err != nil {
				errMsg := fmt.Sprintf("removing torrents: %v", err)
				s.Errors = append(s.Errors, errMsg)
				e.logger.Printf("ERROR: %s", errMsg)
			}
		}
	}

	// Pause
	if len(s.Paused) > 0 {
		hashes := extractHashes(s.Paused)
		e.logger.Printf("Pausing %d torrents...", len(hashes))
		if err := e.client.PauseTorrents(hashes); err != nil {
			errMsg := fmt.Sprintf("pausing torrents: %v", err)
			s.Errors = append(s.Errors, errMsg)
			e.logger.Printf("ERROR: %s", errMsg)
		}
	}

	// Tag
	if len(s.Tagged) > 0 {
		// Group by the tag recorded on each result when it was built.
		tagGroups := make(map[string][]string)
		for _, t := range s.Tagged {
			if t.Tag == "" {
				continue
			}
			tagGroups[t.Tag] = append(tagGroups[t.Tag], t.TorrentHash)
		}
		for tag, hashes := range tagGroups {
			e.logger.Printf("Tagging %d torrents with '%s'...", len(hashes), tag)
			if err := e.client.AddTags(hashes, tag); err != nil {
				errMsg := fmt.Sprintf("tagging torrents: %v", err)
				s.Errors = append(s.Errors, errMsg)
				e.logger.Printf("ERROR: %s", errMsg)
			}
		}
	}
}

func extractHashes(results []ActionResult) []string {
	hashes := make([]string, len(results))
	for i, r := range results {
		hashes[i] = r.TorrentHash
	}
	return hashes
}

// deleteDataOrDefault resolves a *bool DeleteData pointer, falling back to false if nil.
// In production, applyDefaults() ensures this is never nil, but tests may construct
// configs directly without calling Load().
func deleteDataOrDefault(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}

func hasDiskSpaceCondition(node *config.ConditionNode) bool {
	if node == nil {
		return false
	}
	if node.DiskSpace != nil {
		return true
	}
	for _, child := range node.All {
		if hasDiskSpaceCondition(&child) {
			return true
		}
	}
	for _, child := range node.Any {
		if hasDiskSpaceCondition(&child) {
			return true
		}
	}
	if node.Not != nil {
		return hasDiskSpaceCondition(node.Not)
	}
	return false
}

func findDiskSpaceCondition(node *config.ConditionNode) *config.DiskSpaceCondition {
	if node == nil {
		return nil
	}
	if node.DiskSpace != nil {
		return node.DiskSpace
	}
	for _, child := range node.All {
		if dc := findDiskSpaceCondition(&child); dc != nil {
			return dc
		}
	}
	for _, child := range node.Any {
		if dc := findDiskSpaceCondition(&child); dc != nil {
			return dc
		}
	}
	return nil
}

// RuleResult groups actions by the rule that triggered them.
type RuleResult struct {
	Name    string
	Actions []ActionResult
}

// GroupByRule groups all actions in the summary by rule name.
// Rules with no actions are NOT listed — only rules that acted on at least
// one torrent appear. Order follows the order actions were appended
// (removals first, then pauses, then tags, then notify-only).
func (s *Summary) GroupByRule() []RuleResult {
	seen := make(map[string]int) // rule name → index in result
	var result []RuleResult

	addAction := func(name string, a ActionResult) {
		idx, ok := seen[name]
		if ok {
			result[idx].Actions = append(result[idx].Actions, a)
		} else {
			seen[name] = len(result)
			result = append(result, RuleResult{Name: name, Actions: []ActionResult{a}})
		}
	}

	for _, a := range s.Removed {
		addAction(a.RuleName, a)
	}
	for _, a := range s.Paused {
		addAction(a.RuleName, a)
	}
	for _, a := range s.Tagged {
		addAction(a.RuleName, a)
	}
	for _, a := range s.Notified {
		addAction(a.RuleName, a)
	}

	// Ensure empty rules without actions are NOT listed.
	// (rules with no matches don't produce ActionResult entries.)

	return result
}

// FormatSummary returns a human-readable summary string of the run.
func FormatSummary(s *Summary) string {
	reclaimedGB := float64(s.ReclaimedBytes) / (1024 * 1024 * 1024)

	var sb strings.Builder

	// ── Activity section ──
	sb.WriteString("Activity\n")
	sb.WriteString(fmt.Sprintf("  Checked: %d   Removed: %d", s.TotalTorrents, len(s.Removed)))
	if len(s.Removed) > 0 && s.ReclaimedBytes > 0 {
		sb.WriteString(fmt.Sprintf(" (%.1f GB)", reclaimedGB))
	}
	sb.WriteString(fmt.Sprintf("   Paused: %d\n", len(s.Paused)))
	sb.WriteString(fmt.Sprintf("  Tagged: %d   Notify: %d   Errors: %d\n", len(s.Tagged), len(s.Notified), len(s.Errors)))

	// ── Disk section ──
	sb.WriteString("\nDisk\n")
	if s.DiskSpace != nil {
		freeGB := float64(s.DiskSpace.FreeBytes) / (1024 * 1024 * 1024)
		sb.WriteString(fmt.Sprintf("  Free: %.1f GB", freeGB))
		if len(s.Removed) > 0 && s.ReclaimedBytes > 0 {
			sb.WriteString(fmt.Sprintf("   Reclaimed: %.1f GB", reclaimedGB))
		}
		sb.WriteString("\n")
	} else {
		sb.WriteString("  (unavailable)\n")
	}

	// ── Rules section ──
	rules := s.GroupByRule()
	if len(rules) > 0 {
		sb.WriteString("\nRules\n")
		for _, r := range rules {
			statusIcon := RuleStatusIcon(r.Actions)
			actionType := DominantActionType(r.Actions)
			sb.WriteString(fmt.Sprintf("%s %s — %s %d\n", statusIcon, r.Name, actionType, len(r.Actions)))
			for _, a := range r.Actions {
				line := fmt.Sprintf("  • %s", a.TorrentName)
				sb.WriteString(truncateLine(line, 60) + "\n")
			}
		}
	}

	// ── Errors section ──
	if len(s.Errors) > 0 {
		sb.WriteString("\nErrors\n")
		for _, e := range s.Errors {
			sb.WriteString(fmt.Sprintf("  • %s\n", e))
		}
	}

	// ── Footer ──
	if s.DryRun {
		sb.WriteString("\nDry run — no changes made\n")
	}

	return sb.String()
}

// truncateLine truncates s to maxLen characters, appending "..." if it exceeded the limit.
func truncateLine(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// RuleStatusIcon returns an icon representing the actions in a rule result.
func RuleStatusIcon(actions []ActionResult) string {
	if len(actions) == 0 {
		return "➖"
	}
	for _, a := range actions {
		if a.Type() == "remove" {
			return "✅"
		}
	}
	for _, a := range actions {
		if a.Type() == "pause" {
			return "⏸️"
		}
	}
	for _, a := range actions {
		if a.Type() == "tag" {
			return "🏷️"
		}
	}
	return "⚠️" // notify_only
}

// DominantActionType returns a human-readable label for the actions in a rule result.
func DominantActionType(actions []ActionResult) string {
	if len(actions) == 0 {
		return "no matches"
	}
	var removed, paused, tagged, notified int
	for _, a := range actions {
		switch a.Type() {
		case "remove":
			removed++
		case "pause":
			paused++
		case "tag":
			tagged++
		case "notify_only":
			notified++
		}
	}
	if removed > 0 {
		return "removed"
	}
	if paused > 0 {
		return "paused"
	}
	if tagged > 0 {
		return "tagged"
	}
	return "notified"
}

// Type returns the action type for this result.
func (a ActionResult) Type() string {
	return a.ActionType
}
