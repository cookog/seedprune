package engine

import "time"

// Clock provides the current time, enabling deterministic time in tests.
type Clock interface {
	Now() time.Time
}

// RealClock uses time.Now() for production.
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now() }
