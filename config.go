package queue

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/redis/go-redis/v9"
)

// NewDriverFromEnv creates a queue driver based on environment variables.
// If using the "database" driver, you must pass your application's existing *sql.DB connection.
// If using "memory" or "redis", you can pass nil for the db argument.
func NewDriverFromEnv(db *sql.DB) (Driver, error) {
	connection := getEnv("QUEUE_CONNECTION", "memory")
	queueName := getEnv("QUEUE_NAME", "default")

	switch strings.ToLower(connection) {
	case "memory", "sync":
		return NewMemoryDriver(), nil

	case "redis":
		host := getEnv("REDIS_HOST", "127.0.0.1")
		portStr := getEnv("REDIS_PORT", "6379")
		port, err := strconv.Atoi(portStr)
		if err != nil {
			return nil, fmt.Errorf("invalid REDIS_PORT: %w", err)
		}

		password := getEnv("REDIS_PASSWORD", "")
		dbNumStr := getEnv("REDIS_DB", "0")
		dbNum, _ := strconv.Atoi(dbNumStr)

		client := redis.NewClient(&redis.Options{
			Addr:     fmt.Sprintf("%s:%d", host, port),
			Password: password,
			DB:       dbNum,
		})

		// Ping to verify connection immediately
		if err := client.Ping(context.Background()).Err(); err != nil {
			return nil, fmt.Errorf("redis connection failed: %w", err)
		}

		return NewRedisDriver(client, queueName), nil

	case "database", "sql":
		if db == nil {
			return nil, fmt.Errorf("database driver requires a valid *sql.DB connection passed to NewDriverFromEnv")
		}

		dialect := getEnv("DB_DRIVER", "mysql")

		// Read the new environment variable (defaults to false for safety)
		skipLocked := getEnv("QUEUE_SKIP_LOCKED", "false") == "true"

		return NewSQLDriver(db, queueName, dialect, skipLocked), nil

	default:
		return nil, fmt.Errorf("unsupported QUEUE_CONNECTION: %s", connection)
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
