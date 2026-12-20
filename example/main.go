package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mwangaben/queue" // Replace with your module path
)

// ==========================================
// 1. DEFINE YOUR JOBS (Laravel Style)
// ==========================================

type SendWelcomeEmail struct {
	queue.BaseJob // Embed to get default MaxTries() and Timeout()
	UserID        int
	Email         string
}

// Handle is where the work happens.
func (j *SendWelcomeEmail) Handle(ctx context.Context) error {
	slog.Info("Sending welcome email...", "user_id", j.UserID, "email", j.Email)

	// Simulate API call
	time.Sleep(2 * time.Second)

	// Simulate a random failure to test retries!
	if j.UserID == 42 {
		return fmt.Errorf("SMTP server timeout")
	}

	slog.Info("Email sent successfully!")
	return nil
}

// Custom timeout for this specific job
func (j *SendWelcomeEmail) Timeout() time.Duration {
	return 5 * time.Second
}

// Failed is called if the job exceeds MaxTries (Laravel's $failed method)
func (j *SendWelcomeEmail) Failed(err error) {
	slog.Error("ALERT: Welcome email permanently failed!", "user_id", j.UserID, "error", err)
	// Here you would send a Slack notification or log to a `failed_jobs` DB table
}

// ==========================================
// 2. BOOTSTRAP AND RUN
// ==========================================

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	// 1. Register Job Types (Crucial for the worker to deserialize them)
	queue.Register(&SendWelcomeEmail{})

	// 2. Initialize Driver and Manager
	driver := queue.NewMemoryDriver()
	manager := queue.NewManager(driver)

	// 3. Dispatch Jobs!
	slog.Info("Dispatching jobs...")

	// Job 1: Runs immediately
	manager.Dispatch(&SendWelcomeEmail{UserID: 1, Email: "john@app.com"}).Push()

	// Job 2: Delayed by 3 seconds (Laravel's ->delay())
	manager.Dispatch(&SendWelcomeEmail{UserID: 2, Email: "jane@app.com"}).
		Delay(3 * time.Second).
		Push()

	// Job 3: Will fail and retry automatically (User 42 triggers the mock error)
	manager.Dispatch(&SendWelcomeEmail{UserID: 42, Email: "fail@app.com"}).
		On("emails"). // Push to a different queue channel
		Push()

	// 4. Start Workers in background goroutines
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Worker for "default" queue
	go queue.NewWorker(manager, "default", logger).Run(ctx)
	// Worker for "emails" queue
	go queue.NewWorker(manager, "emails", logger).Run(ctx)

	slog.Info("System running. Press Ctrl+C to stop.")

	// 5. Graceful Shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("Shutting down workers...")
	cancel()                    // Cancels the context, stopping the worker loops gracefully
	time.Sleep(1 * time.Second) // Allow final logs to flush
}
