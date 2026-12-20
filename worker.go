package queue

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"
)

// Worker consumes jobs from a specific queue.
type Worker struct {
	manager  *Manager
	queue    string
	logger   *slog.Logger
	interval time.Duration // Polling interval for the driver
}

func NewWorker(manager *Manager, queue string, logger *slog.Logger) *Worker {
	return &Worker{
		manager:  manager,
		queue:    queue,
		logger:   logger,
		interval: 500 * time.Millisecond, // Poll every 500ms
	}
}

// Run starts the worker loop. It blocks until the context is cancelled.
func (w *Worker) Run(ctx context.Context) {
	w.logger.Info("Worker started", "queue", w.queue)

	for {
		select {
		case <-ctx.Done():
			w.logger.Info("Worker shutting down gracefully...")
			return
		default:
			w.processNextJob(ctx)
		}
	}
}

func (w *Worker) processNextJob(ctx context.Context) {
	env, err := w.manager.driver.Pop(w.queue)
	if err != nil {
		if errors.Is(err, ErrQueueEmpty) {
			time.Sleep(w.interval) // Sleep to prevent 100% CPU usage
			return
		}
		w.logger.Error("Driver pop failed", "error", err)
		time.Sleep(time.Second)
		return
	}

	// 1. Resolve the job struct from the registry
	job, err := Resolve(env.Type)
	if err != nil {
		w.logger.Error("Failed to resolve job type", "type", env.Type, "error", err)
		return
	}

	// 2. Unmarshal the JSON payload into the struct
	if err := json.Unmarshal(env.Data, job); err != nil {
		w.logger.Error("Failed to unmarshal job data", "type", env.Type, "error", err)
		return
	}

	// 3. Inject attempts (if using BaseJob)
	// 3. Inject attempts (if the job embeds BaseJob)
	if attemptable, ok := job.(interface{ SetAttempts(int) }); ok {
		attemptable.SetAttempts(env.Attempts + 1)
	}
	env.Attempts++

	w.logger.Info("Processing job", "id", env.ID, "type", env.Type, "attempt", env.Attempts)

	// 4. Execute with Timeout
	jobCtx, cancel := context.WithTimeout(ctx, env.Timeout)
	defer cancel()

	err = job.Handle(jobCtx)

	// 5. Handle Success or Failure
	if err != nil {
		w.handleFailure(env, job, err)
	} else {
		w.logger.Info("Job completed successfully", "id", env.ID)
	}
}

func (w *Worker) handleFailure(env *Envelope, job Job, err error) {
	w.logger.Error("Job failed", "id", env.ID, "error", err, "attempt", env.Attempts)

	if env.Attempts < env.MaxTries {
		// Exponential backoff: 1s, 2s, 4s, 8s...
		delay := time.Duration(1<<uint(env.Attempts-1)) * time.Second
		w.logger.Info("Releasing job for retry", "id", env.ID, "delay", delay)
		w.manager.driver.Release(env, delay)
		return
	}

	// Max tries exceeded. Mark as permanently failed.
	if failable, ok := job.(Failable); ok {
		failable.Failed(err)
	}
	w.logger.Error("Job permanently failed and discarded", "id", env.ID)
}
