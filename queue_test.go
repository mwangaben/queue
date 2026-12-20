package queue

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

// ==========================================
// MOCK JOB FOR TESTING
// ==========================================

type MockJob struct {
	BaseJob
	Payload    string `json:"payload"`
	ShouldFail bool   `json:"should_fail"`
}

// executionCount tracks how many times a specific job payload was processed
var executionCount sync.Map

func (j *MockJob) Handle(ctx context.Context) error {
	// Increment the execution counter for this specific payload
	count, _ := executionCount.LoadOrStore(j.Payload, 0)
	executionCount.Store(j.Payload, count.(int)+1)

	if j.ShouldFail {
		return errors.New("intentional failure")
	}
	return nil
}

// Override default MaxTries to make the test run faster
func (j *MockJob) MaxTries() int { return 2 }

// ==========================================
// TESTS
// ==========================================

func TestDispatchAndPop(t *testing.T) {
	Register(&MockJob{})
	driver := NewMemoryDriver()
	manager := NewManager(driver)

	// 1. Push a job
	err := manager.Dispatch(&MockJob{Payload: "test1"}).Push()
	if err != nil {
		t.Fatalf("failed to push: %v", err)
	}

	// 2. Pop it back out
	env, err := driver.Pop("default")
	if err != nil {
		t.Fatalf("failed to pop: %v", err)
	}

	// 3. Verify the registry correctly mapped the type name
	if env.Type != "MockJob" {
		t.Errorf("expected type MockJob, got %s", env.Type)
	}
}

func TestDelayedJob(t *testing.T) {
	driver := NewMemoryDriver()
	manager := NewManager(driver)

	// Push a job with a 100ms delay
	err := manager.Dispatch(&MockJob{Payload: "delayed"}).Delay(100 * time.Millisecond).Push()
	if err != nil {
		t.Fatalf("failed to push: %v", err)
	}

	// Attempt to pop immediately - it should be empty because the job is delayed
	_, err = driver.Pop("default")
	if !errors.Is(err, ErrQueueEmpty) {
		t.Fatalf("expected ErrQueueEmpty immediately after push, got %v", err)
	}

	// Wait for the delay to pass
	time.Sleep(150 * time.Millisecond)

	// Now it should be available
	env, err := driver.Pop("default")
	if err != nil {
		t.Fatalf("expected job to be available after delay, got %v", err)
	}
	if env.Type != "MockJob" {
		t.Errorf("expected MockJob, got %s", env.Type)
	}
}

func TestWorkerRetriesAndFailure(t *testing.T) {
	Register(&MockJob{})
	driver := NewMemoryDriver()
	manager := NewManager(driver)

	payload := "fail_" + t.Name() // Unique payload for this test run

	// Dispatch a job that is guaranteed to fail
	err := manager.Dispatch(&MockJob{Payload: payload, ShouldFail: true}).Push()
	if err != nil {
		t.Fatalf("failed to push: %v", err)
	}

	// Discard logs during test to keep output clean
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start the worker in the background
	worker := NewWorker(manager, "default", logger)
	go worker.Run(ctx)

	// The worker will process it (Attempt 1), fail, wait 1s,
	// process it again (Attempt 2), fail, and then permanently discard it.
	time.Sleep(2 * time.Second)

	cancel() // Stop the worker

	// Verify the job was executed exactly 2 times (our custom MaxTries)
	countVal, ok := executionCount.Load(payload)
	if !ok {
		t.Fatal("job was never executed")
	}

	count := countVal.(int)
	if count != 2 {
		t.Errorf("expected job to be executed 2 times (MaxTries), but was executed %d times", count)
	}
}
