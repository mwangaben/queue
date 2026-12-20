package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

type SQLDriver struct {
	db         *sql.DB
	queue      string
	dialect    string
	skipLocked bool // NEW: Controls whether to use SKIP LOCKED
}

// Update the constructor to accept the new boolean
func NewSQLDriver(db *sql.DB, queue string, dialect string, skipLocked bool) *SQLDriver {
	return &SQLDriver{
		db:         db,
		queue:      queue,
		dialect:    dialect,
		skipLocked: skipLocked,
	}
}

func (d *SQLDriver) p(n int) string {
	if d.dialect == "postgres" {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
}

func (d *SQLDriver) Push(env *Envelope) error {
	payload, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("sql push marshal: %w", err)
	}

	query := fmt.Sprintf(`
		INSERT INTO queue_jobs (id, queue, payload, attempts, available_at) 
		VALUES (%s, %s, %s, %s, %s)
	`, d.p(1), d.p(2), d.p(3), d.p(4), d.p(5))

	_, err = d.db.Exec(query, env.ID, env.Queue, payload, env.Attempts, env.AvailableAt)
	return err
}

func (d *SQLDriver) Pop(queue string) (*Envelope, error) {
	ctx := context.Background()

	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// FIX: Dynamically append SKIP LOCKED if enabled in the config
	skipLockedClause := ""
	if d.skipLocked {
		skipLockedClause = " SKIP LOCKED"
	}

	selectQuery := fmt.Sprintf(`
		SELECT id, payload 
		FROM queue_jobs 
		WHERE queue = %s AND available_at <= %s 
		ORDER BY available_at ASC 
		LIMIT 1 
		FOR UPDATE%s
	`, d.p(1), d.p(2), skipLockedClause) // Inject the clause here

	var id string
	var payload []byte

	err = tx.QueryRowContext(ctx, selectQuery, queue, time.Now()).Scan(&id, &payload)
	if err == sql.ErrNoRows {
		return nil, ErrQueueEmpty
	}
	if err != nil {
		return nil, fmt.Errorf("sql pop select: %w", err)
	}

	deleteQuery := fmt.Sprintf(`DELETE FROM queue_jobs WHERE id = %s`, d.p(1))
	_, err = tx.ExecContext(ctx, deleteQuery, id)
	if err != nil {
		return nil, fmt.Errorf("sql pop delete: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	var env Envelope
	if err := json.Unmarshal(payload, &env); err != nil {
		return nil, fmt.Errorf("sql pop unmarshal: %w", err)
	}

	return &env, nil
}

func (d *SQLDriver) Delete(id string) error {
	return nil
}

func (d *SQLDriver) Release(env *Envelope, delay time.Duration) error {
	env.AvailableAt = time.Now().Add(delay)
	return d.Push(env)
}
