package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/mwangaben/queue" // Ensure this matches your actual go.mod module name
	// ⚠️ IMPORTANT: Uncomment the blank import for the database driver you are using!
	_ "github.com/go-sql-driver/mysql" // For MySQL
	_ "github.com/lib/pq"              // For Postgres
	// _ "modernc.org/sqlite"             // For SQLite (Pure Go, great for local testing)
)

// ==========================================
// 1. DEFINE YOUR JOB STRUCT
// ==========================================
type SendWelcomeEmail struct {
	queue.BaseJob
	UserID int    `json:"user_id"`
	Email  string `json:"email"`
}

func (j *SendWelcomeEmail) Handle(ctx context.Context) error {
	slog.Info("Sending welcome email...", "user_id", j.UserID, "email", j.Email)
	time.Sleep(2 * time.Second)
	if j.UserID == 42 {
		return fmt.Errorf("SMTP server timeout")
	}
	slog.Info("Email sent successfully!")
	return nil
}

func (j *SendWelcomeEmail) Timeout() time.Duration { return 5 * time.Second }

func (j *SendWelcomeEmail) Failed(err error) {
	slog.Error("ALERT: Welcome email permanently failed!", "user_id", j.UserID, "error", err)
}

// ==========================================
// 2. MAIN FUNCTION
// ==========================================
func main() {
	_ = godotenv.Load()
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	// Register Job Types
	queue.Register(&SendWelcomeEmail{})

	// ==========================================
	// DYNAMIC DRIVER INITIALIZATION
	// ==========================================
	var db *sql.DB
	connectionType := os.Getenv("QUEUE_CONNECTION")

	if connectionType == "database" || connectionType == "sql" {
		dbDriver := os.Getenv("DB_DRIVER")
		dbDSN := os.Getenv("DB_DSN")

		if dbDriver == "" || dbDSN == "" {
			logger.Error("QUEUE_CONNECTION is 'database', but DB_DRIVER or DB_DSN is missing in .env")
			os.Exit(1)
		}

		logger.Info("Connecting to database for queue...", "driver", dbDriver)
		var err error
		db, err = sql.Open(dbDriver, dbDSN)
		if err != nil {
			logger.Error("Failed to open database", "error", err)
			os.Exit(1)
		}
		defer db.Close()

		// Verify the connection is actually alive
		if err := db.Ping(); err != nil {
			logger.Error("Failed to ping database", "error", err)
			os.Exit(1)
		}
	}

	// Build the Queue Driver automatically from .env!
	driver, err := queue.NewDriverFromEnv(db)
	if err != nil {
		logger.Error("Failed to initialize queue driver", "error", err)
		os.Exit(1)
	}

	// ==========================================
	// START WORKER & DISPATCH
	// ==========================================
	manager := queue.NewManager(driver)
	queueName := os.Getenv("QUEUE_NAME")
	if queueName == "" {
		queueName = "default"
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go queue.NewWorker(manager, queueName, logger).Run(ctx)

	logger.Info("Dispatching jobs...")
	manager.Dispatch(&SendWelcomeEmail{UserID: 1, Email: "john@app.com"}).Push()
	manager.Dispatch(&SendWelcomeEmail{UserID: 2, Email: "jane@app.com"}).Delay(3 * time.Second).Push()
	manager.Dispatch(&SendWelcomeEmail{UserID: 42, Email: "fail@app.com"}).Push()

	logger.Info("System running. Press Ctrl+C to stop.")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down workers...")
	cancel()
	time.Sleep(1 * time.Second)
}
