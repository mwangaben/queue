package queue

import (
	"context"
	"time"
)

// Job is the interface that all queue jobs must implement.
type Job interface {
	Handle(ctx context.Context) error
}

// Failable allows a job to define custom failure logic.
type Failable interface {
	Failed(err error)
}

// Configurable allows a job to define its own retries and timeouts.
type Configurable interface {
	MaxTries() int
	Timeout() time.Duration
}

// BaseJob provides default implementations for Configurable and tracking attempts.
// Embed this in your job structs to get Laravel-like defaults.
type BaseJob struct {
	Attempts int `json:"-"` // Tracked internally by the worker, not serialized
}

func (b *BaseJob) MaxTries() int          { return 3 }                // Default 3 tries
func (b *BaseJob) Timeout() time.Duration { return 60 * time.Second } // Default 60s timeout

// FIX: Add this method so the worker can inject the attempt count
func (b *BaseJob) SetAttempts(attempts int) {
	b.Attempts = attempts
}
