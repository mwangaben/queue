package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisDriver struct {
	client *redis.Client
	queue  string // The Redis key name, e.g., "queues:default"
}

func NewRedisDriver(client *redis.Client, queue string) *RedisDriver {
	return &RedisDriver{
		client: client,
		queue:  fmt.Sprintf("queues:%s", queue),
	}
}

func (d *RedisDriver) Push(env *Envelope) error {
	data, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("redis push marshal: %w", err)
	}

	ctx := context.Background()
	// Score is the exact UnixNano timestamp when the job becomes available
	score := float64(env.AvailableAt.UnixNano())

	return d.client.ZAdd(ctx, d.queue, redis.Z{
		Score:  score,
		Member: string(data),
	}).Err()
}

func (d *RedisDriver) Pop(queue string) (*Envelope, error) {
	ctx := context.Background()
	now := float64(time.Now().UnixNano())

	// 1. Find the highest priority job that is due (score <= now)
	// ZRANGEBYSCORE gets items from lowest score to 'now', limit 1 gets the oldest due job
	results, err := d.client.ZRangeByScore(ctx, d.queue, &redis.ZRangeBy{
		Min:    "-inf",
		Max:    fmt.Sprintf("%f", now),
		Offset: 0,
		Count:  1,
	}).Result()

	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, ErrQueueEmpty
	}

	payload := results[0]

	// 2. Atomically remove it from the queue (prevents two workers from grabbing the same job)
	removed, err := d.client.ZRem(ctx, d.queue, payload).Result()
	if err != nil || removed == 0 {
		return nil, ErrQueueEmpty // Another worker beat us to it
	}

	// 3. Unmarshal back into Envelope
	var env Envelope
	if err := json.Unmarshal([]byte(payload), &env); err != nil {
		return nil, fmt.Errorf("redis pop unmarshal: %w", err)
	}

	return &env, nil
}

func (d *RedisDriver) Delete(id string) error {
	// In this ZSET implementation, jobs are deleted during Pop().
	// This method is a no-op but satisfies the interface.
	return nil
}

func (d *RedisDriver) Release(env *Envelope, delay time.Duration) error {
	env.AvailableAt = time.Now().Add(delay)
	return d.Push(env)
}
