package engine

import (
	"context"
	"time"

	"github.com/cookog/seedprune/internal/qbittorrent"
	"github.com/stretchr/testify/mock"
)

// MockClock is a mock implementation of Clock for testing.
type MockClock struct {
	mock.Mock
}

func (m *MockClock) Now() time.Time {
	args := m.Called()
	return args.Get(0).(time.Time)
}

// FakeClock always returns the same time, without call-count enforcement.
// Use this when the exact number of Now() calls isn't part of the test assertion.
type FakeClock struct {
	T time.Time
}

func (f FakeClock) Now() time.Time { return f.T }

var _ Clock = FakeClock{}

// MockDiskChecker is a mock implementation of DiskChecker for testing.
type MockDiskChecker struct {
	mock.Mock
}

func (m *MockDiskChecker) CheckDiskSpace(path string) (*DiskSpaceInfo, error) {
	args := m.Called(path)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*DiskSpaceInfo), args.Error(1)
}

// MockTorrentClient is a mock implementation of qbittorrent.TorrentClient for testing.
type MockTorrentClient struct {
	mock.Mock
}

func (m *MockTorrentClient) GetTorrents(filter string) ([]qbittorrent.Torrent, error) {
	args := m.Called(filter)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]qbittorrent.Torrent), args.Error(1)
}

func (m *MockTorrentClient) GetServerState() (*qbittorrent.ServerState, error) {
	args := m.Called()
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*qbittorrent.ServerState), args.Error(1)
}

func (m *MockTorrentClient) DeleteTorrents(hashes []string, deleteFiles bool) error {
	args := m.Called(hashes, deleteFiles)
	return args.Error(0)
}

func (m *MockTorrentClient) PauseTorrents(hashes []string) error {
	args := m.Called(hashes)
	return args.Error(0)
}

func (m *MockTorrentClient) AddTags(hashes []string, tags string) error {
	args := m.Called(hashes, tags)
	return args.Error(0)
}

// Compile-time interface checks.
var _ Clock = (*MockClock)(nil)
var _ DiskChecker = (*MockDiskChecker)(nil)
var _ qbittorrent.TorrentClient = (*MockTorrentClient)(nil)

// helper to make a context quickly in tests.
func ctx() context.Context { return context.Background() }

// boolPtr returns a pointer to b, useful for constructing config literals in tests.
func boolPtr(b bool) *bool { return &b }
