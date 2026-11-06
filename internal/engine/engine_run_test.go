package engine

import (
	"errors"
	"log"
	"testing"
	"time"

	"github.com/cookog/seedprune/internal/config"
	"github.com/cookog/seedprune/internal/qbittorrent"
	"github.com/stretchr/testify/suite"
)

// EngineRunTestSuite tests the Engine.Run() method with mock dependencies.
type EngineRunTestSuite struct {
	suite.Suite
	client      *MockTorrentClient
	diskChecker *MockDiskChecker
	logger      *log.Logger
}

func (s *EngineRunTestSuite) SetupTest() {
	s.client = new(MockTorrentClient)
	s.diskChecker = new(MockDiskChecker)
	s.logger = log.New(log.Writer(), "", 0)
}

// newEngine creates an engine with a FakeClock pinned to a fixed time.
func (s *EngineRunTestSuite) newEngine(cfg *config.Config, dryRun bool) *Engine {
	e := NewEngine(s.client, cfg, dryRun, s.logger)
	e.SetClock(FakeClock{T: time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)})
	e.SetDiskChecker(s.diskChecker)
	return e
}

// --- Test cases ---

func (s *EngineRunTestSuite) TestRun_FetchTorrentsError() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:      "test",
				Action:    config.Action{Type: "remove"},
				Condition: &config.ConditionNode{Field: "ratio", Op: "gt", Value: 1},
			},
		},
	}

	s.client.On("GetTorrents", "all").Return(nil, errors.New("connection refused"))

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().Error(err)
	s.Require().Nil(summary)
	s.Require().Contains(err.Error(), "fetching torrents")
	s.client.AssertExpectations(s.T())
}

func (s *EngineRunTestSuite) TestRun_EmptyTorrents() {
	cfg := &config.Config{QBit: config.QBitConfig{URL: "http://localhost"}}

	s.client.On("GetTorrents", "all").Return([]qbittorrent.Torrent{}, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Equal(0, summary.TotalTorrents)
	s.Assert().Empty(summary.Removed)
	s.client.AssertExpectations(s.T())
}

func (s *EngineRunTestSuite) TestRun_ServerStateError() {
	cfg := &config.Config{QBit: config.QBitConfig{URL: "http://localhost"}}

	s.client.On("GetTorrents", "all").Return([]qbittorrent.Torrent{}, nil)
	s.client.On("GetServerState").Return(nil, errors.New("timeout"))

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Nil(summary.DiskSpace)
	s.client.AssertExpectations(s.T())
}

func (s *EngineRunTestSuite) TestRun_RemoveAction() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:      "remove-old",
				Action:    config.Action{Type: "remove"},
				Condition: &config.ConditionNode{Field: "ratio", Op: "gt", Value: 1.0},
			},
		},
	}

	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "Low Ratio", Ratio: 0.5, AddedOn: now.Add(-100 * time.Hour).Unix()},
		{Hash: "bbb", Name: "High Ratio", Ratio: 3.0, AddedOn: now.Add(-200 * time.Hour).Unix()},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	s.client.On("DeleteTorrents", []string{"bbb"}, false).Return(nil)

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Equal(2, summary.TotalTorrents)
	s.Assert().Len(summary.Removed, 1)
	s.Assert().Equal("High Ratio", summary.Removed[0].TorrentName)
	s.Assert().Equal("bbb", summary.Removed[0].TorrentHash)
	s.client.AssertExpectations(s.T())
}

func (s *EngineRunTestSuite) TestRun_PauseAction() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:      "pause-stalled",
				Action:    config.Action{Type: "pause"},
				Condition: &config.ConditionNode{Field: "ratio", Op: "lt", Value: 0.5},
			},
		},
	}

	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "Stalled", Ratio: 0.2, AddedOn: now.Add(-100 * time.Hour).Unix()},
		{Hash: "bbb", Name: "Good", Ratio: 2.0, AddedOn: now.Add(-200 * time.Hour).Unix()},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	s.client.On("PauseTorrents", []string{"aaa"}).Return(nil)

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Paused, 1)
	s.Assert().Equal("Stalled", summary.Paused[0].TorrentName)
	s.client.AssertExpectations(s.T())
}

func (s *EngineRunTestSuite) TestRun_DryRunDoesNotExecute() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:      "remove",
				Action:    config.Action{Type: "remove"},
				Condition: &config.ConditionNode{Field: "ratio", Op: "gt", Value: 1.0},
			},
		},
	}

	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	torrents := []qbittorrent.Torrent{
		{Hash: "bbb", Name: "High Ratio", Ratio: 3.0, AddedOn: now.Add(-200 * time.Hour).Unix()},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	// No DeleteTorrents, PauseTorrents, or AddTags should be called

	e := s.newEngine(cfg, true)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Removed, 1)
	// The mock's AssertExpectations will fail if DeleteTorrents was unexpectedly called.
	s.client.AssertNumberOfCalls(s.T(), "DeleteTorrents", 0)
}

func (s *EngineRunTestSuite) TestRun_NotifyOnlyAction() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:      "notify-bad",
				Action:    config.Action{Type: "notify_only"},
				Condition: &config.ConditionNode{Field: "ratio", Op: "lt", Value: 0.1},
			},
		},
	}

	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "Bad", Ratio: 0.05, AddedOn: now.Add(-100 * time.Hour).Unix()},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Notified, 1)
	s.Assert().Len(summary.Removed, 0)
	s.Assert().Len(summary.Paused, 0)
	s.Assert().Len(summary.Tagged, 0)
	s.client.AssertExpectations(s.T())
}

func (s *EngineRunTestSuite) TestRun_TagAction() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:   "tag-old",
				Action: config.Action{Type: "tag", TagWith: "old-torrent"},
				Condition: &config.ConditionNode{
					Field: "added_hours", Op: "gt", Value: float64(500),
				},
			},
		},
	}

	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "Old Torrent", Ratio: 0.5, AddedOn: now.Add(-600 * time.Hour).Unix()},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	s.client.On("AddTags", []string{"aaa"}, "old-torrent").Return(nil)

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Tagged, 1)
	s.Assert().Equal("Old Torrent", summary.Tagged[0].TorrentName)
	s.client.AssertExpectations(s.T())
}

func (s *EngineRunTestSuite) TestRun_MultipleRules_AlreadyActedPreventsDoubleAction() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:      "rule-1",
				Action:    config.Action{Type: "remove"},
				Condition: &config.ConditionNode{Field: "ratio", Op: "gt", Value: 1.0},
			},
			{
				Name:      "rule-2",
				Action:    config.Action{Type: "pause"},
				Condition: &config.ConditionNode{Field: "ratio", Op: "gt", Value: 0.5},
			},
		},
	}

	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "Good", Ratio: 3.0, AddedOn: now.Add(-100 * time.Hour).Unix()},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	s.client.On("DeleteTorrents", []string{"aaa"}, false).Return(nil)
	// No PauseTorrents should be called because the torrent was already acted on

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Removed, 1)
	s.Assert().Len(summary.Paused, 0) // not paused because already removed
	s.client.AssertNumberOfCalls(s.T(), "PauseTorrents", 0)
}

func (s *EngineRunTestSuite) TestRun_DeleteActionFails() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:      "remove",
				Action:    config.Action{Type: "remove"},
				Condition: &config.ConditionNode{Field: "ratio", Op: "gt", Value: 1.0},
			},
		},
	}

	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "Good", Ratio: 3.0, AddedOn: now.Add(-100 * time.Hour).Unix()},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	s.client.On("DeleteTorrents", []string{"aaa"}, false).Return(errors.New("api error"))

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err) // Run itself doesn't fail on action errors
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Errors, 1)
	s.Assert().Contains(summary.Errors[0], "removing torrents")
}

func (s *EngineRunTestSuite) TestRun_RuleDisabled() {
	disabled := false
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:      "disabled-rule",
				Action:    config.Action{Type: "remove"},
				Condition: &config.ConditionNode{Field: "ratio", Op: "gt", Value: 1.0},
				Enabled:   &disabled,
			},
		},
	}

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "Good", Ratio: 3.0, AddedOn: time.Now().Add(-100 * time.Hour).Unix()},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	// No DeleteTorrents expected

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Removed, 0)
	s.client.AssertNumberOfCalls(s.T(), "DeleteTorrents", 0)
}

func (s *EngineRunTestSuite) TestRun_NoCondition_MatchesAll() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:   "remove-all",
				Action: config.Action{Type: "remove"},
			},
		},
	}

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "T1", Ratio: 1.0},
		{Hash: "bbb", Name: "T2", Ratio: 2.0},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	s.client.On("DeleteTorrents", []string{"aaa", "bbb"}, false).Return(nil)

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Removed, 2)
}

func (s *EngineRunTestSuite) TestRun_WithFilters() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:   "remove-movies",
				Action: config.Action{Type: "remove"},
				Filters: &config.RuleFilters{
					Categories: []string{"movies"},
				},
			},
		},
	}

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "Movie", Category: "movies"},
		{Hash: "bbb", Name: "TV Show", Category: "tv"},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	s.client.On("DeleteTorrents", []string{"aaa"}, false).Return(nil)

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Removed, 1)
	s.Assert().Equal("Movie", summary.Removed[0].TorrentName)
}

func (s *EngineRunTestSuite) TestRun_DeleteDataTrue() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:      "remove-with-data",
				Action:    config.Action{Type: "remove", DeleteData: boolPtr(true)},
				Condition: &config.ConditionNode{Field: "ratio", Op: "gt", Value: 1.0},
			},
		},
	}

	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "Good", Ratio: 3.0, AddedOn: now.Add(-100 * time.Hour).Unix()},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	s.client.On("DeleteTorrents", []string{"aaa"}, true).Return(nil)

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Removed, 1)
	s.Assert().True(summary.Removed[0].DeleteData, "ActionResult.DeleteData should be true")
	s.client.AssertExpectations(s.T())
}

func (s *EngineRunTestSuite) TestRun_DeleteDataMixedPerRule() {
	// Rule 1 removes with delete_data, rule 2 removes without.
	// The DeleteTorrents call for rule 1's match must use true,
	// and rule 2's match must use false.
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:      "remove-data",
				Action:    config.Action{Type: "remove", DeleteData: boolPtr(true)},
				Condition: &config.ConditionNode{Field: "ratio", Op: "gt", Value: 2.0},
			},
			{
				Name:      "remove-no-data",
				Action:    config.Action{Type: "remove", DeleteData: boolPtr(false)},
				Condition: &config.ConditionNode{Field: "ratio", Op: "gt", Value: 1.0},
			},
		},
	}

	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "High Ratio", Ratio: 5.0, AddedOn: now.Add(-100 * time.Hour).Unix()},
		{Hash: "bbb", Name: "Medium Ratio", Ratio: 1.5, AddedOn: now.Add(-100 * time.Hour).Unix()},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	// "aaa" matches rule 1 (ratio > 2) with delete_data=true — alreadyActed prevents rule 2
	s.client.On("DeleteTorrents", []string{"aaa"}, true).Return(nil)
	// "bbb" only matches rule 2 (ratio > 1, but not > 2) with delete_data=false
	s.client.On("DeleteTorrents", []string{"bbb"}, false).Return(nil)

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Removed, 2)

	// Find each result by hash and check DeleteData
	dataByHash := map[string]bool{}
	for _, r := range summary.Removed {
		dataByHash[r.TorrentHash] = r.DeleteData
	}
	s.Assert().True(dataByHash["aaa"], "High Ratio should have DeleteData=true from rule 'remove-data'")
	s.Assert().False(dataByHash["bbb"], "Medium Ratio should have DeleteData=false from rule 'remove-no-data'")

	s.client.AssertExpectations(s.T())
}

func (s *EngineRunTestSuite) TestRun_DeleteDataDefaultsFallback() {
	// Simulate what config.Load() produces when defaults.delete_data=true
	// and a rule doesn't explicitly set delete_data. After applyDefaults(),
	// Action.DeleteData will be &true (non-nil), so the engine should honor it.
	cfg := &config.Config{
		QBit:     config.QBitConfig{URL: "http://localhost"},
		Defaults: config.Defaults{DeleteData: true},
		Rules: []config.Rule{
			{
				Name:      "remove-with-global-default",
				Action:    config.Action{Type: "remove", DeleteData: boolPtr(true)}, // simulate applyDefaults() output
				Condition: &config.ConditionNode{Field: "ratio", Op: "gt", Value: 1.0},
			},
		},
	}

	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)

	torrents := []qbittorrent.Torrent{
		{Hash: "aaa", Name: "Good", Ratio: 3.0, AddedOn: now.Add(-100 * time.Hour).Unix()},
	}

	s.client.On("GetTorrents", "all").Return(torrents, nil)
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1e12}, nil)
	s.client.On("DeleteTorrents", []string{"aaa"}, true).Return(nil)

	e := s.newEngine(cfg, false)
	summary, err := e.Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Removed, 1)
	s.Assert().True(summary.Removed[0].DeleteData, "ActionResult.DeleteData should be true from global default")
	s.client.AssertExpectations(s.T())
}

// TestRun_DiskCondition_FailsClosedWhenServerStateUnavailable verifies that a
// rule with a disk_space condition (no path) is skipped entirely when
// qBittorrent's server state cannot be fetched, instead of being evaluated
// against 0 bytes free — which would trigger min_free_gb and mass-delete.
func (s *EngineRunTestSuite) TestRun_DiskCondition_FailsClosedWhenServerStateUnavailable() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:    "disk-prune",
				Action:  config.Action{Type: "remove"},
				Filters: &config.RuleFilters{Status: []string{"uploading"}},
				Condition: &config.ConditionNode{
					DiskSpace: &config.DiskSpaceCondition{MinFreeGB: ptrInt64(50)},
				},
			},
		},
	}

	t := qbittorrent.Torrent{Name: "aaa", Hash: "h1", State: "uploading", Ratio: 3}
	s.client.On("GetTorrents", "all").Return([]qbittorrent.Torrent{t}, nil)
	s.client.On("GetServerState").Return(nil, errors.New("connection timeout"))

	summary, err := s.newEngine(cfg, false).Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Empty(summary.Removed)
	s.Assert().Len(summary.Errors, 1)
	s.Assert().Contains(summary.Errors[0], "disk space unavailable")
	s.client.AssertNumberOfCalls(s.T(), "DeleteTorrents", 0)
}

// TestRun_DiskCondition_PathUsesLocalStats verifies that a disk_space
// condition with an explicit path is evaluated against local statfs even when
// qBittorrent reports plenty of free space, and that the same values drive
// the strategy gate (no divergent second data source).
func (s *EngineRunTestSuite) TestRun_DiskCondition_PathUsesLocalStats() {
	gb := int64(1024 * 1024 * 1024)
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:     "disk-prune",
				Action:   config.Action{Type: "remove"},
				Strategy: "remove_largest",
				Filters:  &config.RuleFilters{Status: []string{"uploading"}},
				Condition: &config.ConditionNode{
					DiskSpace: &config.DiskSpaceCondition{Path: "/data", MinFreeGB: ptrInt64(100)},
				},
			},
		},
	}

	large := qbittorrent.Torrent{Name: "large", Hash: "h1", State: "uploading", Ratio: 3, Size: 10 * gb}
	small := qbittorrent.Torrent{Name: "small", Hash: "h2", State: "uploading", Ratio: 2, Size: 5 * gb}
	s.client.On("GetTorrents", "all").Return([]qbittorrent.Torrent{large, small}, nil)
	// qBittorrent reports 10 TiB free: if the engine (wrongly) used server
	// state, the 100 GiB condition would not trigger and nothing is removed.
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 10 * 1024 * gb}, nil)
	// Local disk is nearly full: 50 GiB free < 100 GiB threshold -> triggered.
	s.diskChecker.On("CheckDiskSpace", "/data").Return(&DiskSpaceInfo{FreeBytes: 50 * gb, TotalBytes: 1000 * gb}, nil)
	s.client.On("DeleteTorrents", []string{"h1", "h2"}, false).Return(nil)

	summary, err := s.newEngine(cfg, false).Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Len(summary.Removed, 2)
	s.Assert().Equal("large", summary.Removed[0].TorrentName) // remove_largest order
	s.Assert().Equal("small", summary.Removed[1].TorrentName)
	s.client.AssertExpectations(s.T())
}

// TestRun_DiskCondition_PathCheckFails_FailsClosed verifies that a rule is
// skipped — not evaluated against qBittorrent's server state — when the local
// statfs check for its explicit path fails.
func (s *EngineRunTestSuite) TestRun_DiskCondition_PathCheckFails_FailsClosed() {
	cfg := &config.Config{
		QBit: config.QBitConfig{URL: "http://localhost"},
		Rules: []config.Rule{
			{
				Name:    "disk-prune",
				Action:  config.Action{Type: "remove"},
				Filters: &config.RuleFilters{Status: []string{"uploading"}},
				Condition: &config.ConditionNode{
					DiskSpace: &config.DiskSpaceCondition{Path: "/data", MinFreeGB: ptrInt64(50)},
				},
			},
		},
	}

	t := qbittorrent.Torrent{Name: "aaa", Hash: "h1", State: "uploading", Ratio: 3}
	s.client.On("GetTorrents", "all").Return([]qbittorrent.Torrent{t}, nil)
	// Server state says the disk is nearly full, but it must not be used
	// because the condition names an explicit local path.
	s.client.On("GetServerState").Return(&qbittorrent.ServerState{FreeSpaceOnDisk: 1024 * 1024}, nil)
	s.diskChecker.On("CheckDiskSpace", "/data").Return(nil, errors.New("statfs failed"))

	summary, err := s.newEngine(cfg, false).Run(ctx())
	s.Require().NoError(err)
	s.Require().NotNil(summary)
	s.Assert().Empty(summary.Removed)
	s.Assert().Len(summary.Errors, 1)
	s.Assert().Contains(summary.Errors[0], "cannot check disk space")
	s.client.AssertNumberOfCalls(s.T(), "DeleteTorrents", 0)
}

func TestEngineRunTestSuite(t *testing.T) {
	suite.Run(t, new(EngineRunTestSuite))
}
