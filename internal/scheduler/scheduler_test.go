package scheduler

import (
	"context"
	"errors"
	"log"
	"testing"
	"time"

	"github.com/cookog/seedprune/internal/config"
	"github.com/cookog/seedprune/internal/engine"
	"github.com/cookog/seedprune/internal/notify"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
)

// mockNotifier records calls for testing.
type mockNotifier struct {
	name        string
	sendErr     error
	sendCalled  int
	lastSummary *engine.Summary
}

func (m *mockNotifier) Send(summary *engine.Summary) error {
	m.sendCalled++
	m.lastSummary = summary
	return m.sendErr
}

func (m *mockNotifier) Name() string { return m.name }

// SchedulerTestSuite tests the scheduler using mock dependencies.
type SchedulerTestSuite struct {
	suite.Suite
	runner    *MockRunner
	notifiers []notify.Notifier
	logger    *log.Logger
}

func (s *SchedulerTestSuite) SetupTest() {
	s.runner = new(MockRunner)
	s.notifiers = nil
	s.logger = log.New(log.Writer(), "", 0)
}

func (s *SchedulerTestSuite) newScheduler(cfg *config.Config) *Scheduler {
	return New(s.runner, cfg, s.notifiers, s.logger)
}

func (s *SchedulerTestSuite) TestRunOnce_Success() {
	cfg := &config.Config{
		Schedule: config.Schedule{Mode: "once"},
	}

	summary := &engine.Summary{
		TotalTorrents: 10,
		Removed:       []engine.ActionResult{{TorrentName: "t1", TorrentHash: "aaa"}},
	}

	s.runner.On("Run", context.Background()).Return(summary, nil)

	sch := s.newScheduler(cfg)
	err := sch.runOnce()
	s.Require().NoError(err)
	s.runner.AssertExpectations(s.T())
}

func (s *SchedulerTestSuite) TestRunOnce_RunnerError() {
	cfg := &config.Config{
		Schedule: config.Schedule{Mode: "once"},
	}

	s.runner.On("Run", context.Background()).Return(nil, errors.New("fetch failed"))

	sch := s.newScheduler(cfg)
	err := sch.runOnce()
	s.Require().Error(err)
	s.Require().Contains(err.Error(), "fetch failed")
	s.runner.AssertExpectations(s.T())
}

func (s *SchedulerTestSuite) TestRunOnce_WithNotifications() {
	notif := &mockNotifier{name: "test"}
	s.notifiers = []notify.Notifier{notif}

	cfg := &config.Config{
		Schedule: config.Schedule{Mode: "once"},
	}

	summary := &engine.Summary{
		TotalTorrents: 5,
		Removed:       []engine.ActionResult{{TorrentName: "t1", TorrentHash: "aaa"}},
	}

	s.runner.On("Run", context.Background()).Return(summary, nil)

	sch := s.newScheduler(cfg)
	err := sch.runOnce()
	s.Require().NoError(err)
	s.Require().Equal(1, notif.sendCalled)
	s.Require().Equal(summary, notif.lastSummary)
}

func (s *SchedulerTestSuite) TestSendNotifications_SkipsWhenEmpty() {
	notif := &mockNotifier{name: "test"}
	s.notifiers = []notify.Notifier{notif}

	cfg := &config.Config{Schedule: config.Schedule{Mode: "once"}}
	sch := s.newScheduler(cfg)

	summary := &engine.Summary{TotalTorrents: 10}
	sch.sendNotifications(summary)
	s.Require().Equal(0, notif.sendCalled, "should skip when no actions or errors")
}

func (s *SchedulerTestSuite) TestSendNotifications_SendsOnErrors() {
	notif := &mockNotifier{name: "test"}
	s.notifiers = []notify.Notifier{notif}

	cfg := &config.Config{Schedule: config.Schedule{Mode: "once"}}
	sch := s.newScheduler(cfg)

	summary := &engine.Summary{
		Errors: []string{"something went wrong"},
	}
	sch.sendNotifications(summary)
	s.Require().Equal(1, notif.sendCalled, "should send when errors present")
}

func (s *SchedulerTestSuite) TestSendNotifications_NotifierError() {
	notif := &mockNotifier{name: "failer", sendErr: errors.New("send failed")}
	s.notifiers = []notify.Notifier{notif}

	cfg := &config.Config{Schedule: config.Schedule{Mode: "once"}}
	sch := s.newScheduler(cfg)

	summary := &engine.Summary{
		Removed: []engine.ActionResult{{TorrentName: "t", TorrentHash: "h"}},
	}
	// Should not panic or return error — just log
	sch.sendNotifications(summary)
	s.Require().Equal(1, notif.sendCalled)
}

func (s *SchedulerTestSuite) TestStart_DefaultModeIsOnce() {
	cfg := &config.Config{
		Schedule: config.Schedule{Mode: ""}, // empty defaults to once
	}

	summary := &engine.Summary{TotalTorrents: 0}
	s.runner.On("Run", context.Background()).Return(summary, nil)

	sch := s.newScheduler(cfg)
	err := sch.Start()
	s.Require().NoError(err)
	s.runner.AssertExpectations(s.T())
}

func (s *SchedulerTestSuite) TestRunDaemonLoop_Tick() {
	cfg := &config.Config{Schedule: config.Schedule{Mode: "daemon"}}
	sch := s.newScheduler(cfg)

	summary := &engine.Summary{TotalTorrents: 3}
	s.runner.On("Run", mock.Anything).Return(summary, nil)

	tickCh := make(chan time.Time, 1)

	// Tick once
	tickCh <- time.Now()

	// Run the loop in a goroutine and cancel after a short time
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- sch.runDaemonLoop(ctx, tickCh, nil)
	}()

	select {
	case <-done:
		// ctx.Err() is the expected exit path via context deadline
	case <-time.After(500 * time.Millisecond):
		s.T().Fatal("runDaemonLoop did not return")
	}

	s.runner.AssertCalled(s.T(), "Run", mock.Anything)
}

func TestSchedulerTestSuite(t *testing.T) {
	suite.Run(t, new(SchedulerTestSuite))
}
