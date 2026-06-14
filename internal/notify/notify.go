package notify

import "github.com/cookog/seedprune/internal/engine"

// Notifier sends execution summaries to notification channels.
type Notifier interface {
	Send(summary *engine.Summary) error
	Name() string
}
