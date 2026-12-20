# 🚀 The Go Expressive Suite

A collection of lightweight, production-ready, and highly expressive packages for Go, heavily inspired by the elegance of the Laravel framework.

Instead of fighting with boilerplate, complex mutexes, and raw standard library parsing, this suite provides clean, fluent APIs for **CLI Commands**, **Task Scheduling**, **Email Sending**, and **Background Queues**.

## 📦 Table of Contents
1. [Commander (CLI & Artisan)](#-commander-cli--artisan)
2. [Scheduler (Cron & Task Scheduling)](#-scheduler-cron--task-scheduling)
3. [Mailer (Mailables & SMTP)](#-mailer-mailables--smtp)
4. [Queue (Background Jobs)](#-queue-background-jobs)
5. [Putting It All Together](#-putting-it-all-together)
6. [Master Environment Configuration](#-master-environment-configuration)

---

## 🛠️ Commander (CLI & Artisan)

Build beautiful, context-aware CLI commands using Laravel-style signature parsing. By embedding `BaseCommand`, you get instant access to argument parsing, output formatting, and context cancellation.

### Key Features
* **Laravel Signatures:** Define arguments and options intuitively (`mail:send {user} {--queue=sync}`).
* **Zero Boilerplate:** Just embed `BaseCommand` and implement `Handle()`.
* **Context-Aware:** Built-in support for `context.Context` to gracefully abort long-running commands on timeouts.

### Quick Start

```go
package commands

import (
    "github.com/mwangaben/commander"
)

type SendEmail struct {
    commander.BaseCommand // Embed to get Argument(), Option(), Info(), etc.
}

func (c *SendEmail) Signature() string   { return "mail:send {user} {--queue=sync} {--force}" }
func (c *SendEmail) Description() string { return "Send a marketing email to a user" }

func (c *SendEmail) Handle() error {
    user := c.Argument("user")
    queue := c.Option("queue")

    c.Info("Dispatching email to %s via %s queue", user, queue)

    if c.HasOption("force") {
        c.Line("Bypassing opt-out list.")
    }
    
    // Respect context cancellation (e.g., from a scheduler timeout)
    select {
    case <-c.Context().Done():
        return c.Context().Err()
    default:
    }
    
    return nil
}
```

### Signature Syntax Guide

| Syntax | Type | Example | Description |
| :--- | :--- | :--- | :--- |
| `{arg}` | **Required** | `{user}` | Must be provided positionally. |
| `{arg?}` | **Optional** | `{path?}` | Can be omitted. Returns `""`. |
| `{--opt}` | **Boolean** | `{--force}` | Evaluated as `true` if present. |
| `{--opt=val}`| **Default** | `{--queue=sync}` | Accepts a value. Defaults to `val`. |

---

## ⏱️ Scheduler (Cron & Task Scheduling)

A fluent, expressive task scheduler built on top of `robfig/cron`. Define **what** should run and **when** without writing cryptic cron expressions.

### Key Features
* **Fluent API:** `DailyAt(2, 0)`, `EveryMinute()`, `HourlyAt(15, 30)`.
* **Overlap Protection:** `WithoutOverlapping()` prevents concurrent executions of long-running jobs.
* **Startup Validation:** Validates cron expressions and calculates the exact next run time *before* your app boots.

### Quick Start

```go
package main

import (
    "context"
    "time"
    "github.com/mwangaben/scheduler"
)

func main() {
    sched := scheduler.New()

    sched.Schedule("cleanup-temp-files", func(ctx context.Context) {
        // Your logic here
    }).
        DailyAt(2, 0).                 // Runs every day at 02:00 AM
        WithoutOverlapping().          // Skips if previous run is active
        Timeout(30 * time.Minute).     // Cancels context if it takes > 30m
        Register()                     // Validates and adds to cron engine

    sched.Start()
    select {} // Block main thread
}
```

### Available Frequencies

| Method | Cron Equivalent | Description |
| :--- | :--- | :--- |
| `EveryMinute()` | `0 * * * * *` | Runs every minute. |
| `EveryFiveMinutes()`| `0 */5 * * * *` | Runs every 5 minutes. |
| `HourlyAt(15, 30)` | `0 15,30 * * * *` | Runs at specific minutes past the hour. |
| `DailyAt(14, 30)` | `0 30 14 * * *` | Runs daily at a specific time. |
| `WeeklyOn(Mon, 9, 0)`| `0 0 9 * * 1` | Runs weekly on a specific day/time. |

---

## 📬 Mailer (Mailables & SMTP)

Send beautifully styled, template-driven emails using an elegant, chainable syntax. Supports environment-aware driver switching (Log, Mailhog, Gmail/SMTP).

### Key Features
* **Fluent Builder:** `To()`, `Subject()`, `View()`.
* **Embedded Templates:** Use Go's `//go:embed` to compile HTML templates directly into your binary.
* **Implicit TLS Support:** Natively handles Port 465 (Gmail) and Port 587 (STARTTLS).

### Quick Start

```go
package emails

import (
    "embed"
    "github.com/mwangaben/mailer"
)

//go:embed views/emails/*.html
var emailTemplates embed.FS

type WelcomeEmail struct {
    mailer.BaseMailable
    UserName string
}

func (e *WelcomeEmail) Build() *mailer.Message {
    tplBytes, _ := emailTemplates.ReadFile("views/emails/welcome.html")
    
    e.Subject("Welcome to the platform!").
        View(string(tplBytes), map[string]any{"UserName": e.UserName})
        
    return e.Message()
}
```

### Sending the Email

```go
// Automatically builds the correct driver (Log vs SMTP) based on .env
mail, _ := mailer.NewFromEnv(os.Stdout, logger)

email := &emails.WelcomeEmail{UserName: "John"}
mail.To("john@example.com", "John Doe").Send(context.Background(), email)
```

---

## 📦 Queue (Background Jobs)

A robust, multi-driver background job queue. Dispatch jobs, handle retries with exponential backoff, and gracefully manage timeouts.

### Key Features
* **Multiple Drivers:** Memory (dev), Redis (high-throughput), SQL (Postgres/MySQL).
* **Reflection Registry:** Safely serializes/deserializes strongly-typed Go structs to JSON.
* **Advanced SQL Locking:** Uses `FOR UPDATE SKIP LOCKED` for massive horizontal scaling.

### Quick Start

```go
package jobs

import (
    "context"
    "github.com/mwangaben/queue"
)

type ProcessUpload struct {
    queue.BaseJob // Embed for default MaxTries() and Timeout()
    FileID string `json:"file_id"`
}

func (j *ProcessUpload) Handle(ctx context.Context) error {
    // Process the file...
    return nil
}

func (j *ProcessUpload) Failed(err error) {
    // Called if the job exceeds MaxTries
}
```

### Dispatching & Running

```go
// 1. Register the job type for JSON deserialization
queue.Register(&jobs.ProcessUpload{})

// 2. Build driver from .env (Memory, Redis, or SQL)
driver, _ := queue.NewDriverFromEnv(dbConnection)
manager := queue.NewManager(driver)

// 3. Dispatch with a delay!
manager.Dispatch(&jobs.ProcessUpload{FileID: "123"}).
    Delay(5 * time.Second).
    Push()

// 4. Start the worker
go queue.NewWorker(manager, "default", logger).Run(ctx)
```

### SQL Database Schema (For Postgres/MySQL Driver)
If using the `database` queue connection, run this schema:

```sql
CREATE TABLE queue_jobs (
    id VARCHAR(36) PRIMARY KEY,
    queue VARCHAR(50) NOT NULL,
    payload JSONB NOT NULL,          -- Use JSON for MySQL
    attempts INTEGER NOT NULL DEFAULT 0,
    available_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_queue_available ON queue_jobs(queue, available_at);
```

---

## 🔗 Putting It All Together

Here is how beautifully these four packages integrate into a single, cohesive application entrypoint (`main.go`).

In this example, we define a **Command** that dispatches a **Queued Job**, which sends an **Email**, and we schedule a background worker to process it, while also exposing a CLI interface.

```go
package main

import (
    "context"
    "log/slog"
    "os"
    "os/signal"
    "syscall"

    "github.com/joho/godotenv"
    "github.com/mwangaben/commander"
    "github.com/mwangaben/mailer"
    "github.com/mwangaben/queue"
    "github.com/mwangaben/scheduler"
)

func main() {
    _ = godotenv.Load()
    logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

    // 1. Initialize Mailer (Reads MAIL_MAILER from .env)
    mail, _ := mailer.NewFromEnv(os.Stdout, logger)

    // 2. Initialize Queue (Reads QUEUE_CONNECTION from .env)
    queue.Register(&SendWelcomeEmailJob{mail: mail})
    queueDriver, _ := queue.NewDriverFromEnv(nil)
    queueManager := queue.NewManager(queueDriver)

    // 3. Initialize Commander
    cmdr := commander.NewCommander(commander.WithLogger(logger))
    cmdr.Register(&SendEmailCommand{queueManager: queueManager})

    // 4. Initialize Scheduler
    sched := scheduler.New(scheduler.WithLogger(logger))
    
    // Schedule the Commander to run via the Scheduler!
    sched.Schedule("daily-marketing", func(ctx context.Context) {
        cmdr.Call(ctx, "mail:send", "john_doe", "--queue=high")
    }).DailyAt(8, 0).WithoutOverlapping().Register()

    // 5. Start Background Worker & Scheduler
    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()

    go queue.NewWorker(queueManager, "default", logger).Run(ctx)
    sched.Start()

    // 6. Execution Mode (CLI vs Daemon)
    if len(os.Args) > 1 {
        // CLI Mode: go run main.go mail:send jane_doe
        cmdr.Run(os.Args)
    } else {
        // Daemon Mode: Wait for OS signals
        quit := make(chan os.Signal, 1)
        signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
        <-quit
        
        logger.Info("Shutting down gracefully...")
        cancel() // Stops Queue Worker
        <-sched.Stop().Done() // Stops Scheduler
    }
}
```

---

## ⚙️ Master Environment Configuration

Create a `.env` file in the root of your project to control the behavior of the entire suite without changing a single line of Go code.

```env
# ==========================================
# APP CONFIGURATION
# ==========================================
APP_NAME="Go Expressive App"
APP_ENV=local

# ==========================================
# QUEUE CONFIGURATION
# ==========================================
# Supported: "memory", "redis", "database"
QUEUE_CONNECTION=memory
QUEUE_NAME=default

# Redis Config (if QUEUE_CONNECTION=redis)
REDIS_HOST=127.0.0.1
REDIS_PORT=6379
REDIS_PASSWORD=
REDIS_DB=0

# Database Config (if QUEUE_CONNECTION=database)
DB_DRIVER=postgres # or "mysql"
DB_DSN=postgres://user:pass@localhost:5432/dbname?sslmode=disable
# Enable SKIP LOCKED for high-concurrency SQL polling (Postgres 9.5+, MySQL 8.0+, MariaDB 10.6+)
QUEUE_SKIP_LOCKED=true

# ==========================================
# MAIL CONFIGURATION
# ==========================================
# Supported: "log", "smtp"
MAIL_MAILER=log
MAIL_HOST=localhost
MAIL_PORT=1025
MAIL_USERNAME=null
MAIL_PASSWORD=null
MAIL_FROM_ADDRESS="hello@example.com"
MAIL_FROM_NAME="${APP_NAME}"
```

### Local Development Workflow
1. Set `QUEUE_CONNECTION=memory` and `MAIL_MAILER=log`.
2. Run `go run main.go mail:send test_user`.
3. Watch the job process instantly in your terminal, and see the fully rendered HTML email print directly to your console logs!

### Production Workflow
1. Set `QUEUE_CONNECTION=redis` and `MAIL_MAILER=smtp` (with Gmail App Passwords or Mailgun credentials).
2. Deploy your single compiled binary to your server.
3. Run `./my-app` as a systemd daemon. The scheduler will trigger commands, the Redis queue will buffer them across multiple worker nodes, and the SMTP driver will securely deliver the emails.

---

## 📄 License

MIT License. Feel free to use, modify, and distribute in your personal and commercial projects.