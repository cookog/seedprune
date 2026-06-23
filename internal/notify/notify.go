package notify

import (
	"net/http"

	"github.com/cookog/seedprune/internal/engine"
)

// Notifier sends execution summaries to notification channels.
type Notifier interface {
	Send(summary *engine.Summary) error
	Name() string
}

// HTTPDoer is the interface for making HTTP requests, enabling mock-based testing.
// Both *http.Client and *httptest.Server satisfy the Do method signature,
// though for notifier testing httptest.NewServer is the preferred approach.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}
