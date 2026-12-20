package queue

import (
	"encoding/json"
	"errors"
	"sync"
	"time"
)

var ErrQueueEmpty = errors.New("queue: no jobs available")

// Envelope is the wrapper that gets serialized and stored in the driver.
type Envelope struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"`
	Data        json.RawMessage `json:"data"`
	Queue       string          `json:"queue"`
	Attempts    int             `json:"attempts"`
	MaxTries    int             `json:"max_tries"`
	Timeout     time.Duration   `json:"timeout"`
	AvailableAt time.Time       `json:"available_at"`
}

// Driver defines the contract for queue backends (Memory, Redis, SQS, etc.)
type Driver interface {
	Push(env *Envelope) error
	Pop(queue string) (*Envelope, error)
	Delete(id string) error
	Release(env *Envelope, delay time.Duration) error
}

// --- Memory Driver (For local dev / testing) ---

type MemoryDriver struct {
	mu   sync.Mutex
	jobs map[string]*Envelope // ID -> Envelope
}

func NewMemoryDriver() *MemoryDriver {
	return &MemoryDriver{jobs: make(map[string]*Envelope)}
}

func (d *MemoryDriver) Push(env *Envelope) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.jobs[env.ID] = env
	return nil
}

func (d *MemoryDriver) Pop(queue string) (*Envelope, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now()
	for id, env := range d.jobs {
		if env.Queue == queue && !now.Before(env.AvailableAt) {
			delete(d.jobs, id) // Remove from queue
			return env, nil
		}
	}
	return nil, ErrQueueEmpty
}

func (d *MemoryDriver) Delete(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.jobs, id)
	return nil
}

func (d *MemoryDriver) Release(env *Envelope, delay time.Duration) error {
	env.AvailableAt = time.Now().Add(delay)
	return d.Push(env)
}
