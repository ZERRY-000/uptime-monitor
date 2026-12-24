package scheduler

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"uptime-monitor/internal/queue"
)

// These tests need TEST_DATABASE_URL and TEST_REDIS_URL and are skipped without them. Each test
// migrates a Postgres schema of its own and drops it afterwards. Redis has no schemas, so they
// use its database 15 and empty it: the app's own data in database 0 is safe.

type env struct {
	*Scheduler
	t *testing.T
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dsn, redisURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_REDIS_URL")
	if dsn == "" || redisURL == "" {
		t.Skip("TEST_DATABASE_URL or TEST_REDIS_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_" + strings.ToLower(rand.Text())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	opts.DB = 15
	rdb := redis.NewClient(opts)
	t.Cleanup(func() { _ = rdb.Close() })

	e := &env{New(db, rdb), t}
	e.exec(`CREATE SCHEMA ` + schema)
	t.Cleanup(func() { e.exec(`DROP SCHEMA ` + schema + ` CASCADE`) }) // runs before db.Close
	files, _ := filepath.Glob("../../migrations/*.up.sql")             // sorted by name
	if len(files) == 0 {
		t.Fatal("no migrations found")
	}
	for _, f := range files {
		sql, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		e.exec(string(sql))
	}
	if err := rdb.FlushDB(t.Context()).Err(); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	// not t.Context(): that one is already cancelled during cleanup
	if _, err := e.db.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%v\n%s", err, sql)
	}
}

// add creates count monitors, checked every 60 seconds, that became due the given time ago.
func (e *env) add(count int, name string, ago time.Duration) {
	e.t.Helper()
	e.exec(`INSERT INTO monitors (id, name, url, interval_seconds, next_check_at)
		SELECT gen_random_uuid(), $2, 'https://example.com', 60, now() - $3::interval
		FROM generate_series(1, $1)`, count, name, ago)
}

func (e *env) queueDue() {
	e.t.Helper()
	if err := e.Scheduler.queueDue(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
}

// jobs returns the entries of the stream, oldest first.
func (e *env) jobs() []redis.XMessage {
	e.t.Helper()
	msgs, err := e.rdb.XRange(e.t.Context(), queue.Stream, "-", "+").Result()
	if err != nil {
		e.t.Fatal(err)
	}
	return msgs
}

// monitor returns the id and next_check_at of the monitor with this name.
func (e *env) monitor(name string) (id string, next time.Time) {
	e.t.Helper()
	err := e.db.QueryRow(e.t.Context(),
		`SELECT id::text, next_check_at FROM monitors WHERE name = $1`, name).Scan(&id, &next)
	if err != nil {
		e.t.Fatal(err)
	}
	return id, next
}

func TestQueuesOnlyDueMonitors(t *testing.T) {
	e := newEnv(t)
	e.add(1, "due", time.Second)
	e.add(1, "later", -time.Hour)
	e.add(1, "paused", time.Second)
	e.add(1, "deleted", time.Second)
	e.exec(`UPDATE monitors SET is_paused = TRUE WHERE name = 'paused'`)
	e.exec(`UPDATE monitors SET is_delete = TRUE WHERE name = 'deleted'`)
	id, old := e.monitor("due")

	e.queueDue()
	e.queueDue() // the same round must not be queued again

	jobs := e.jobs()
	if len(jobs) != 1 {
		t.Fatalf("jobs = %v, want one", jobs)
	}
	// the contract with the worker: these two fields and nothing else
	got := jobs[0].Values
	if len(got) != 2 || got["monitor_id"] != id || got["scheduled_at"] != old.UTC().Format(time.RFC3339Nano) {
		t.Errorf("job = %v, want monitor %s at the old next_check_at %s", got, id, old.UTC())
	}
	if _, next := e.monitor("due"); !next.Equal(old.Add(time.Minute)) {
		t.Errorf("next_check_at = %s, want one minute after %s", next, old)
	}
}

func TestNoCatchUpAfterDowntime(t *testing.T) {
	e := newEnv(t)
	e.add(1, "Web", 24*time.Hour+30*time.Second) // 1441 rounds missed
	_, old := e.monitor("Web")

	e.queueDue()
	e.queueDue()

	if n := len(e.jobs()); n != 1 {
		t.Errorf("jobs = %d, want 1", n)
	}
	// the rounds keep their rhythm: a whole number of minutes later, in the future
	if _, next := e.monitor("Web"); !next.Equal(old.Add(24*time.Hour + time.Minute)) {
		t.Errorf("next_check_at = %s, want 24h1m after %s", next, old)
	}
}

func TestTwoSchedulersNeverQueueARoundTwice(t *testing.T) {
	e := newEnv(t)
	const monitors = 1000 // many batches, so the two really run side by side
	e.add(monitors, "Web", time.Second)

	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if err := New(e.db, e.rdb).queueDue(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	e.queueDue() // a scheduler that met locked rows may have stopped early

	seen := map[any]bool{}
	for _, j := range e.jobs() {
		if id := j.Values["monitor_id"]; seen[id] {
			t.Errorf("monitor %v queued twice", id)
		} else {
			seen[id] = true
		}
	}
	if len(seen) != monitors {
		t.Errorf("%d monitors queued, want %d", len(seen), monitors)
	}
}

// Fixes the timing that the test above leaves to luck: one scheduler holds the row right now.
func TestSkipsRowsAnotherSchedulerHolds(t *testing.T) {
	e := newEnv(t)
	e.add(1, "held", 2*time.Second)
	e.add(1, "free", time.Second)
	tx, err := e.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(t.Context(), `SELECT FROM monitors WHERE name = 'held' FOR UPDATE`); err != nil {
		t.Fatal(err)
	}

	e.queueDue() // without SKIP LOCKED this waits for the lock and times out

	id, _ := e.monitor("free")
	if jobs := e.jobs(); len(jobs) != 1 || jobs[0].Values["monitor_id"] != id {
		t.Errorf("jobs = %v, want only the free monitor", jobs)
	}
}

func TestFailedRedisWriteRepeatsTheRound(t *testing.T) {
	e := newEnv(t)
	e.add(1, "Web", time.Second)
	_, old := e.monitor("Web")
	// a plain string under the stream's name makes XADD fail
	if err := e.rdb.Set(t.Context(), queue.Stream, "x", 0).Err(); err != nil {
		t.Fatal(err)
	}

	if err := e.Scheduler.queueDue(t.Context()); err == nil {
		t.Fatal("want an error")
	}
	if _, next := e.monitor("Web"); !next.Equal(old) {
		t.Errorf("next_check_at moved from %s to %s", old, next)
	}

	// Redis works again: the round is queued with the same scheduled_at
	if err := e.rdb.Del(t.Context(), queue.Stream).Err(); err != nil {
		t.Fatal(err)
	}
	e.queueDue()
	if jobs := e.jobs(); len(jobs) != 1 || jobs[0].Values["scheduled_at"] != old.UTC().Format(time.RFC3339Nano) {
		t.Errorf("jobs = %v, want one at %s", jobs, old.UTC())
	}
}

func TestDeleteOldChecks(t *testing.T) {
	e := newEnv(t)
	e.add(1, "Web", 0)
	id, _ := e.monitor("Web")
	add := func(count int, ago time.Duration) {
		e.exec(`INSERT INTO checks (id, monitor_id, scheduled_at, checked_at, is_up)
			SELECT gen_random_uuid(), $2::text::uuid, t, t, TRUE
			FROM (SELECT now() - $3::interval - n * interval '1 second' AS t FROM generate_series(1, $1) n) x`, count, id, ago)
	}
	add(cleanupBatchSize+1, 30*24*time.Hour) // more than one batch
	add(2, 29*24*time.Hour)

	if err := e.deleteOldChecks(t.Context()); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := e.db.QueryRow(t.Context(), `SELECT count(*) FROM checks`).Scan(&left); err != nil || left != 2 {
		t.Errorf("checks left = %d (%v), want 2", left, err)
	}
}

func TestRunStopsWhenCancelled(t *testing.T) {
	e := newEnv(t)
	e.add(1, "Web", time.Second)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { e.Run(ctx); close(done) }()

	for deadline := time.Now().Add(5 * time.Second); len(e.jobs()) == 0; {
		if time.Now().After(deadline) {
			t.Fatal("nothing was queued")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
}
