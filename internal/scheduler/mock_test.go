package scheduler

import (
	"context"

	"github.com/cookog/seedprune/internal/engine"
	"github.com/stretchr/testify/mock"
)

// MockRunner is a mock implementation of engine.Runner for scheduler tests.
type MockRunner struct {
	mock.Mock
}

func (m *MockRunner) Run(ctx context.Context) (*engine.Summary, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*engine.Summary), args.Error(1)
}

var _ engine.Runner = (*MockRunner)(nil)
