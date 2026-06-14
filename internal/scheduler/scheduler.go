package scheduler

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cookog/seedprune/internal/config"
	"github.com/cookog/seedprune/internal/engine"
	"github.com/cookog/seedprune/internal/notify"
)

// Scheduler manages the run loop: single-run or daemon mode.
type Scheduler struct {
	eng         *engine.Engine
	cfg         *config.Config
	notifiers   []notify.Notifier
	logger      *log.Logger
}

// New creates a new Scheduler.
func New(eng *engine.Engine, cfg *config.Config, notifiers []notify.Notifier, logger *log.Logger) *Scheduler {
	return &Scheduler{
		eng:       eng,
		cfg:       cfg,
		notifiers: notifiers,
		logger:    logger,
	}
}

// Start begins execution according to the configured schedule mode.
func (s *Scheduler) Start() error {
	switch s.cfg.Schedule.Mode {
	case "once":
		return s.runOnce()
	case "daemon":
		return s.runDaemon()
	default:
		return s.runOnce()
	}
}

func (s *Scheduler) runOnce() error {
	summary, err := s.eng.Run(context.Background())
	if err != nil {
		s.logger.Printf("ERROR: %v", err)
		return err
	}
	s.logger.Print(engine.FormatSummary(summary))
	s.sendNotifications(summary)
	return nil
}

func (s *Scheduler) runDaemon() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	// Run on start
	if s.cfg.Schedule.RunOnStart {
		s.runAndNotify(ctx)
	}

	ticker := time.NewTicker(s.cfg.Schedule.Interval)
	defer ticker.Stop()

	s.logger.Printf("Daemon mode: checking every %v", s.cfg.Schedule.Interval)

	for {
		select {
		case <-sigCh:
			s.logger.Println("Shutting down...")
			return nil
		case <-ticker.C:
			s.runAndNotify(ctx)
		}
	}
}

func (s *Scheduler) runAndNotify(ctx context.Context) {
	summary, err := s.eng.Run(ctx)
	if err != nil {
		s.logger.Printf("ERROR: %v", err)
		return
	}
	s.logger.Print(engine.FormatSummary(summary))
	s.sendNotifications(summary)
}

func (s *Scheduler) sendNotifications(summary *engine.Summary) {
	// Only send if something happened
	hasActions := len(summary.Removed)+len(summary.Paused)+len(summary.Tagged) > 0
	hasErrors := len(summary.Errors) > 0

	if !hasActions && !hasErrors {
		return
	}

	for _, n := range s.notifiers {
		s.logger.Printf("Sending notification via %s...", n.Name())
		if err := n.Send(summary); err != nil {
			s.logger.Printf("ERROR: notification via %s failed: %v", n.Name(), err)
		}
	}
}
