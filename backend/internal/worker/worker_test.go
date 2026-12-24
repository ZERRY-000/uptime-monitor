package worker

import (
	"context"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"uptime-monitor/internal/probe"
	"uptime-monitor/internal/queue"
)

// These tests need TEST_DATABASE_URL and TEST_REDIS_URL and are skipped without them. Each test
// migrates a Postgres schema of its own and drops it afterwards. Redis has no schemas, so they
// use its database 14 and empty it (the scheduler's tests use 15, the app 0).

type env struct {
	t    *testing.T
	db   *pgxpool.Pool
	rdb  *redis.Client
	site string       // URL of a fake site
	code atomic.Int64 // the status it answers with
	hits atomic.Int64
	hold atomic.Pointer[chan struct{}] // if set, the site answers once this is closed
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dsn, redisURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_REDIS_URL")
	if dsn == "" || redisURL == "" {
		t.Skip("TEST_DATABASE_URL or TEST_REDIS_URL is not set")
	}
	e := &env{t: t}

	cfg, err := pgxpool.ParseConfig(dsn)
	must(t, err)
	schema := "test_" + strings.ToLower(rand.Text())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	e.db, err = pgxpool.NewWithConfig(t.Context(), cfg)
	must(t, err)
	t.Cleanup(e.db.Close)
	e.exec(`CREATE SCHEMA ` + schema)
	t.Cleanup(func() { e.exec(`DROP SCHEMA ` + schema + ` CASCADE`) })
	files, _ := filepath.Glob("../../migrations/*.up.sql")
	if len(files) == 0 {
		t.Fatal("no migrations found")
	}
	for _, f := range files {
		sql, err := os.ReadFile(f)
		must(t, err)
		e.exec(string(sql))
	}

	opts, err := redis.ParseURL(redisURL)
	must(t, err)
	opts.DB = 14
	e.rdb = redis.NewClient(opts)
	t.Cleanup(func() { _ = e.rdb.Close() })
	must(t, e.rdb.FlushDB(t.Context()).Err())
	must(t, queue.EnsureGroup(t.Context(), e.rdb))

	e.code.Store(200)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.hits.Add(1)
		if hold := e.hold.Load(); hold != nil {
			select {
			case <-*hold:
			case <-r.Context().Done():
			}
		}
		w.WriteHeader(int(e.code.Load()))
	}))
	t.Cleanup(srv.Close)
	e.site = srv.URL
	return e
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	// not t.Context(): that one is already cancelled during cleanup
	_, err := e.db.Exec(context.Background(), sql, args...)
	must(e.t, err)
}

func (e *env) count(sql string, args ...any) (n int) {
	e.t.Helper()
	must(e.t, e.db.QueryRow(e.t.Context(), `SELECT count(*) FROM `+sql, args...).Scan(&n))
	return n
}

func (e *env) failures(id uuid.UUID) (n int) {
	e.t.Helper()
	must(e.t, e.db.QueryRow(e.t.Context(), `SELECT consecutive_failures FROM monitors WHERE id = $1`, id).Scan(&n))
	return n
}

func (e *env) monitor() uuid.UUID {
	e.t.Helper()
	id := uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO monitors (id, name, url) VALUES ($1, 'Test site', $2)`, id, e.site)
	return id
}

func (e *env) newWorker(name string) *Worker {
	return New(e.db, queue.NewConsumer(e.rdb, name), probe.New(func(netip.Addr) bool { return true }))
}

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// round gives the nth round of a monitor.
func round(n int) time.Time { return t0.Add(time.Duration(n) * time.Minute) }

// add queues a job the way the scheduler does.
func (e *env) add(id uuid.UUID, n int) {
	e.t.Helper()
	must(e.t, e.rdb.XAdd(e.t.Context(), &redis.XAddArgs{Stream: queue.Stream, Values: []string{
		"monitor_id", id.String(), "scheduled_at", round(n).Format(time.RFC3339Nano)}}).Err())
}

// start runs a worker. The returned function stops it and waits for it.
func (e *env) start(w *Worker) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); w.Run(ctx) }()
	stop = func() { cancel(); <-done }
	e.t.Cleanup(stop)
	return stop
}

func (e *env) eventually(what string, ok func() bool) {
	e.t.Helper()
	for deadline := time.Now().Add(15 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			e.t.Fatalf("still waiting for: %s", what)
		}
	}
}

// queueEmpty reports that every job was acked and deleted.
func (e *env) queueEmpty() bool {
	e.t.Helper()
	n, err := e.rdb.XLen(e.t.Context(), queue.Stream).Result()
	must(e.t, err)
	p, err := e.rdb.XPending(e.t.Context(), queue.Stream, queue.Group).Result()
	must(e.t, err)
	return n == 0 && p.Count == 0
}

// saveRound saves one result without the queue.
func (e *env) saveRound(id uuid.UUID, n int, up bool) {
	e.t.Helper()
	res := probe.Result{Up: up, Status: 200}
	if !up {
		res = probe.Result{Error: "no answer"}
	}
	job := &queue.Delivery{MonitorID: id, ScheduledAt: round(n)}
	if err := e.newWorker("direct").save(context.Background(), job, round(n), res); err != nil {
		e.t.Error(err) // not Fatal: also called from other goroutines
	}
}

func TestRepeatedJob(t *testing.T) {
	e := newEnv(t)
	e.code.Store(500)
	id := e.monitor()
	for range 4 {
		e.add(id, 1)
	}
	e.start(e.newWorker("a"))
	e.eventually("an empty queue", e.queueEmpty)
	if n := e.count(`checks`); n != 1 {
		t.Errorf("%d checks, want 1", n)
	}
	if n := e.failures(id); n != 1 {
		t.Errorf("%d failures, want 1", n)
	}
	if n := e.count(`checks WHERE is_up = FALSE AND status_code = 500 AND latency_ms >= 0 AND error = 'status 500, expected 200'`); n != 1 {
		t.Error("the check was not stored as expected")
	}
}

func TestThreeFailuresThenRecovery(t *testing.T) {
	e := newEnv(t)
	id := e.monitor()
	e.saveRound(id, 0, true)
	e.saveRound(id, 1, false)
	e.saveRound(id, 2, false)
	if n := e.count(`incidents`); n != 0 {
		t.Fatalf("%d incidents after 2 failures", n)
	}
	e.saveRound(id, 3, false)
	if n := e.count(`incidents WHERE resolved_at IS NULL AND started_at = $1 AND cause = 'no answer'`, round(1)); n != 1 {
		t.Fatal("the 3rd failure must open an incident that starts at the 1st")
	}
	e.saveRound(id, 4, false)
	if n := e.count(`incidents`); n != 1 {
		t.Fatalf("%d incidents after 4 failures, want 1", n)
	}
	e.saveRound(id, 5, true)
	if n := e.count(`incidents WHERE resolved_at = $1`, round(5)); n != 1 || e.failures(id) != 0 {
		t.Error("a success must resolve the incident and reset the failures")
	}
	for n := 6; n <= 8; n++ {
		e.saveRound(id, n, false)
	}
	if n := e.count(`incidents`); n != 2 {
		t.Errorf("%d incidents after going down again, want 2", n)
	}
}

func TestOlderRoundFinishesLate(t *testing.T) {
	e := newEnv(t)
	id := e.monitor()
	for n := 1; n <= 3; n++ {
		e.saveRound(id, n, false)
	}
	e.saveRound(id, 5, true) // resolved
	e.saveRound(id, 4, false)
	if n := e.failures(id); n != 0 {
		t.Errorf("an old failure counted: %d", n)
	}
	for n := 7; n <= 9; n++ {
		e.saveRound(id, n, false)
	}
	e.saveRound(id, 6, true)
	if n := e.count(`incidents WHERE resolved_at IS NULL`); n != 1 {
		t.Error("an old success closed the incident")
	}
	if n := e.count(`checks`); n != 9 {
		t.Errorf("%d checks, want all 9 in the history", n)
	}
}

func TestSavesAtOnce(t *testing.T) {
	e := newEnv(t)
	id := e.monitor()
	var wg sync.WaitGroup
	for n := range 20 {
		for range 2 {
			wg.Go(func() { e.saveRound(id, n%4+1, false) })
		}
	}
	wg.Wait()
	// 4 rounds, 40 saves in any order. Late rounds aren't counted, so 1 to 4 failures are right.
	if n := e.count(`checks`); n != 4 {
		t.Errorf("%d checks, want 4", n)
	}
	if n := e.failures(id); n < 1 || n > 4 {
		t.Errorf("%d failures, want 1 to 4", n)
	}
	want := 0
	if e.failures(id) >= 3 {
		want = 1
	}
	if n := e.count(`incidents`); n != want {
		t.Errorf("%d incidents, want %d", n, want)
	}
}

// Without the row lock, two transactions read the same count and one failure gets lost.
func TestSaveWaitsForTheLock(t *testing.T) {
	e := newEnv(t)
	id := e.monitor()
	tx, err := e.db.Begin(t.Context())
	must(t, err)
	_, err = tx.Exec(t.Context(), `UPDATE monitors SET consecutive_failures = 1 WHERE id = $1`, id)
	must(t, err)

	done := make(chan struct{})
	go func() { defer close(done); e.saveRound(id, 2, false) }()
	select {
	case <-done:
		t.Error("save did not wait")
	case <-time.After(300 * time.Millisecond):
	}
	must(t, tx.Commit(t.Context()))
	<-done
	if n := e.failures(id); n != 2 {
		t.Errorf("%d failures, want 2", n)
	}
}

func TestTwoWorkers(t *testing.T) {
	e := newEnv(t)
	id := e.monitor()
	for n := range 60 {
		e.add(id, n)
	}
	e.start(e.newWorker("a"))
	e.start(e.newWorker("b"))
	e.eventually("an empty queue", e.queueEmpty)
	if n, hits := e.count(`checks WHERE is_up`), e.hits.Load(); n != 60 || hits != 60 {
		t.Errorf("%d checks and %d requests, want 60 of each", n, hits)
	}
}

func TestJobOfADeadWorker(t *testing.T) {
	e := newEnv(t)
	id := e.monitor()
	e.add(id, 1)
	// a worker that takes the job and is never heard of again
	job, err := queue.NewConsumer(e.rdb, "dead").Next(t.Context())
	if err != nil || job == nil {
		t.Fatal(job, err)
	}

	e.start(e.newWorker("alive"))
	time.Sleep(500 * time.Millisecond)
	if e.hits.Load() != 0 {
		t.Fatal("the job was taken over while its worker could still be busy")
	}
	// pretend two minutes went by
	must(t, e.rdb.Do(t.Context(), "XCLAIM", queue.Stream, queue.Group, "dead", 0, job.ID, "IDLE", 120000, "JUSTID").Err())
	e.start(e.newWorker("another")) // looks for left jobs at once, "alive" only every 15 s
	e.eventually("an empty queue", e.queueEmpty)
	if n := e.count(`checks WHERE is_up`); n != 1 {
		t.Errorf("%d checks, want 1", n)
	}
}

func TestDroppedJobs(t *testing.T) {
	e := newEnv(t)
	paused, deleted := e.monitor(), e.monitor()
	e.exec(`UPDATE monitors SET is_paused = TRUE WHERE id = $1`, paused)
	e.exec(`UPDATE monitors SET is_delete = TRUE WHERE id = $1`, deleted)
	for _, id := range []uuid.UUID{paused, deleted, uuid.Must(uuid.NewV7())} {
		e.add(id, 1)
	}
	for _, values := range [][]string{
		{"monitor_id", "nonsense", "scheduled_at", "2026-01-01T00:00:00Z"},
		{"monitor_id", paused.String(), "scheduled_at", "yesterday"},
		{"something", "else"},
	} {
		must(t, e.rdb.XAdd(t.Context(), &redis.XAddArgs{Stream: queue.Stream, Values: values}).Err())
	}
	e.start(e.newWorker("a"))
	e.eventually("an empty queue", e.queueEmpty)
	if n, hits := e.count(`checks`), e.hits.Load(); n != 0 || hits != 0 {
		t.Errorf("%d checks and %d requests, want none", n, hits)
	}
	e.saveRound(paused, 2, false) // paused while the check ran
	if n := e.count(`checks`); n != 0 {
		t.Error("saved a check of a paused monitor")
	}
}

func TestShutdownFinishesTheCheckInHand(t *testing.T) {
	e := newEnv(t)
	hold := make(chan struct{})
	e.hold.Store(&hold)
	id := e.monitor()
	e.add(id, 1)
	stop := e.start(e.newWorker("a"))
	e.eventually("the request", func() bool { return e.hits.Load() == 1 })
	time.AfterFunc(500*time.Millisecond, func() { close(hold) })
	stop()
	if n := e.count(`checks WHERE is_up`); n != 1 || !e.queueEmpty() {
		t.Error("the check in hand was not finished")
	}
}

// A check that shutdown cuts off says nothing about the site.
func TestCutOffCheckIsNotAFailure(t *testing.T) {
	e := newEnv(t)
	hold := make(chan struct{})
	defer close(hold)
	e.hold.Store(&hold)
	id := e.monitor()
	e.add(id, 1)
	w := e.newWorker("a")
	job, err := w.jobs.Next(t.Context())
	if err != nil || job == nil {
		t.Fatal(job, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if err := w.handle(ctx, job); err == nil {
		t.Error("want an error, so that the job is kept")
	}
	if n := e.count(`checks`); n != 0 || e.queueEmpty() {
		t.Error("the job must stay in the queue, with nothing saved")
	}
}

func TestRedisLosesItsData(t *testing.T) {
	e := newEnv(t)
	id := e.monitor()
	e.start(e.newWorker("a"))
	must(t, e.rdb.FlushDB(t.Context()).Err())
	e.add(id, 1)
	e.eventually("the check", func() bool { return e.count(`checks`) == 1 })
}
