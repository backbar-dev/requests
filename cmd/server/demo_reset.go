package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/backbar-dev/circuit/jobs"

	"github.com/backbar-dev/requests/internal/store"
)

// demoResetKind is the job that replaces the shared demonstration's records.
const demoResetKind = "demo-reset"

// nextDemoReset is the first boundary after now of the UTC periods of
// length every, counted from the Unix epoch: with 12h, midnight and noon UTC.
func nextDemoReset(now time.Time, every time.Duration) time.Time {
	return now.UTC().Truncate(every).Add(every)
}

// demoResetKey names one boundary's job, so that every container that
// shares the database schedules it once (jobs.Key).
func demoResetKey(at time.Time) string {
	return fmt.Sprintf("demo-reset-%d", at.Unix())
}

// scheduleDemoReset registers the reset job and queues the next one. A
// database with no request yet is reset at once, so a new demonstration
// starts with the fictional records. Each run queues the following one in
// the same transaction as the reset, and a run missed while the app was
// stopped runs when it starts. This is the app's own timer: the platform
// has no scheduler (Machine, spec/backbar-yaml/v1, "What a service is not").
func scheduleDemoReset(ctx context.Context, st *store.Store, queue *jobs.Queue, every time.Duration, now func() time.Time, log *slog.Logger) error {
	queue.Handle(demoResetKind, func(ctx context.Context, j jobs.Job) error {
		t := now()
		next := nextDemoReset(t, every)
		err := st.ResetDemo(ctx, func(tx *sql.Tx) error {
			_, _, err := queue.EnqueueTx(ctx, tx, demoResetKind, nil, jobs.Key(demoResetKey(next)), jobs.After(next.Sub(t)))
			return err
		})
		if err == nil {
			log.Info("demo reset: restored the fictional club records", "next", next.Format(time.RFC3339))
		}
		return err
	})
	t := now()
	if any, err := st.HasRequests(ctx); err != nil {
		return err
	} else if !any {
		if _, _, err := queue.Enqueue(ctx, demoResetKind, nil, jobs.Key(demoResetKey(t.UTC().Truncate(every)))); err != nil {
			return err
		}
	}
	next := nextDemoReset(t, every)
	_, _, err := queue.Enqueue(ctx, demoResetKind, nil, jobs.Key(demoResetKey(next)), jobs.After(next.Sub(t)))
	log.Info("demo reset: the fictional club records are restored every "+every.String(), "next", next.Format(time.RFC3339))
	return err
}
