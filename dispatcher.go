package queue

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"github.com/google/uuid" // go get github.com/google/uuid
)

// Manager is the central queue instance.
type Manager struct {
	driver Driver
}

func NewManager(driver Driver) *Manager {
	return &Manager{driver: driver}
}

// Dispatch begins building a pending job dispatch.
func (m *Manager) Dispatch(job Job) *PendingJob {
	return &PendingJob{
		manager: m,
		job:     job,
		queue:   "default",
	}
}

// PendingJob provides the fluent Laravel-like API before pushing to the driver.
type PendingJob struct {
	manager *Manager
	job     Job
	queue   string
	delay   time.Duration
}

func (p *PendingJob) On(queue string) *PendingJob {
	p.queue = queue
	return p
}

func (p *PendingJob) Delay(d time.Duration) *PendingJob {
	p.delay = d
	return p
}

// Push finalizes the dispatch and pushes the job to the driver.
func (p *PendingJob) Push() error {
	// 1. Extract configuration from the job (or use defaults)
	maxTries := 3
	timeout := 60 * time.Second

	if cfg, ok := p.job.(Configurable); ok {
		maxTries = cfg.MaxTries()
		timeout = cfg.Timeout()
	}

	// 2. Serialize the job data
	data, err := json.Marshal(p.job)
	if err != nil {
		return fmt.Errorf("queue: failed to marshal job: %w", err)
	}

	// 3. Get the struct name for the registry
	t := reflect.TypeOf(p.job)
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}

	env := &Envelope{
		ID:          uuid.New().String(),
		Type:        t.Name(),
		Data:        data,
		Queue:       p.queue,
		Attempts:    0,
		MaxTries:    maxTries,
		Timeout:     timeout,
		AvailableAt: time.Now().Add(p.delay),
	}

	return p.manager.driver.Push(env)
}
