package worker

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"uptime-monitor/internal/discord"
)

// fakeDiscord collects the messages it accepts. answer can refuse one with another status.
type fakeDiscord struct {
	mu     sync.Mutex
	texts  []string
	tries  []time.Time
	answer func(text string, w http.ResponseWriter) (accepted bool)
	url    string
}

func newFakeDiscord(t *testing.T) *fakeDiscord {
	f := &fakeDiscord{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m struct{ Content string }
		_ = json.NewDecoder(r.Body).Decode(&m)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.tries = append(f.tries, time.Now())
		if f.answer == nil || f.answer(m.Content, w) {
			f.texts = append(f.texts, m.Content)
		}
	}))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *fakeDiscord) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.texts...)
}

func (f *fakeDiscord) tried() []time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]time.Time(nil), f.tries...)
}

// alerter starts one, as a worker does, that looks every 50 ms.
func (e *env) alerter(f *fakeDiscord) (stop func()) {
	e.t.Helper()
	hook, err := discord.New(f.url)
	must(e.t, err)
	a := NewAlerter(e.db, hook)
	a.every = 50 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); a.Run(ctx) }()
	stop = func() { cancel(); <-done }
	e.t.Cleanup(stop)
	return stop
}

func (e *env) incident(monitorID uuid.UUID, cause string, started time.Time, resolved *time.Time) {
	e.t.Helper()
	e.exec(`INSERT INTO incidents (id, monitor_id, cause, started_at, resolved_at) VALUES ($1, $2, $3, $4, $5)`,
		uuid.Must(uuid.NewV7()), monitorID, cause, started, resolved)
}

func (e *env) sentTo(f *fakeDiscord, n int) {
	e.t.Helper()
	e.eventually("the messages", func() bool { return len(f.got()) >= n })
	time.Sleep(200 * time.Millisecond) // time for one too many
	if got := f.got(); len(got) != n {
		e.t.Fatalf("%d messages, want %d: %q", len(got), n, got)
	}
}

func TestAlertOnceOnDownAndOnceOnRecovery(t *testing.T) {
	e, f := newEnv(t), newFakeDiscord(t)
	id := e.monitor()
	e.exec(`UPDATE monitors SET name = '@everyone *hi*' WHERE id = $1`, id)
	for range 3 {
		e.alerter(f)
	}
	now := time.Now()
	e.incident(id, "no answer", now.Add(-90*time.Second), nil)
	e.sentTo(f, 1)
	e.exec(`UPDATE incidents SET resolved_at = $1`, now)
	e.sentTo(f, 2)

	got := f.got()
	if !strings.HasPrefix(got[0], `🔴 **\@everyone \*hi\*** is down`+"\nCause: no answer\nSince: <t:") {
		t.Errorf("down: %q", got[0])
	}
	if want := `🟢 **\@everyone \*hi\*** is up again` + "\nDown for 1m30s"; got[1] != want {
		t.Errorf("recovery: %q, want %q", got[1], want)
	}
	if n := e.count(`incidents WHERE down_notified_at IS NOT NULL AND resolved_notified_at IS NOT NULL`); n != 1 {
		t.Error("the alerts were not marked as sent")
	}
}

func TestAlertIsRetried(t *testing.T) {
	e, f := newEnv(t), newFakeDiscord(t)
	left := 3
	f.answer = func(_ string, w http.ResponseWriter) bool {
		if left == 0 {
			return true
		}
		left--
		w.WriteHeader(503)
		return false
	}
	e.incident(e.monitor(), "no answer", time.Now(), nil)
	e.alerter(f)
	e.sentTo(f, 1)
	tries := f.tried() // waits of 50, 100 and 200 ms
	if d := tries[3].Sub(tries[0]); len(tries) != 4 || d < 350*time.Millisecond {
		t.Errorf("%d tries in %s", len(tries), d)
	}
}

func TestRateLimitHoldsForAllWorkers(t *testing.T) {
	e, f := newEnv(t), newFakeDiscord(t)
	first := true
	f.answer = func(_ string, w http.ResponseWriter) bool {
		if !first {
			return true
		}
		first = false
		w.WriteHeader(429)
		_, _ = w.Write([]byte(`{"retry_after": 1.5}`))
		return false
	}
	e.incident(e.monitor(), "no answer", time.Now(), nil)
	e.alerter(f)
	e.alerter(f)
	e.sentTo(f, 1)
	if tries := f.tried(); len(tries) != 2 || tries[1].Sub(tries[0]) < 1500*time.Millisecond {
		t.Errorf("tries at %v, want 2, at least 1.5 s apart", tries)
	}
}

func TestAnotherWorkerTakesOverTheAlerts(t *testing.T) {
	e, f := newEnv(t), newFakeDiscord(t)
	id := e.monitor()
	stop := e.alerter(f)
	e.incident(id, "first", time.Now(), nil)
	e.sentTo(f, 1)
	e.alerter(f)
	stop()
	e.exec(`UPDATE incidents SET resolved_at = now()`)
	e.sentTo(f, 2)

	// Postgres drops the connection of the one that is left
	e.exec(`SELECT pg_terminate_backend(pid) FROM pg_locks WHERE locktype = 'advisory' AND granted
		AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`)
	e.incident(id, "second", time.Now(), nil)
	e.sentTo(f, 3)
}

func TestRejectedAlertDoesNotBlockOthers(t *testing.T) {
	e, f := newEnv(t), newFakeDiscord(t)
	f.answer = func(text string, w http.ResponseWriter) bool {
		if strings.Contains(text, "strange") {
			w.WriteHeader(400)
			return false
		}
		return true
	}
	e.incident(e.monitor(), "strange", time.Now().Add(-time.Minute), nil)
	e.incident(e.monitor(), "normal", time.Now(), nil)
	e.alerter(f)
	e.sentTo(f, 1)
}

func TestAlertsThatAreNotSent(t *testing.T) {
	e, f := newEnv(t), newFakeDiscord(t)
	deleted := e.monitor()
	e.exec(`UPDATE monitors SET is_delete = TRUE WHERE id = $1`, deleted)
	e.incident(deleted, "deleted", time.Now(), nil)
	old := time.Now().Add(-25 * time.Hour)
	e.incident(e.monitor(), "history", old.Add(-time.Hour), &old)
	e.incident(e.monitor(), "still down", old, nil)
	e.alerter(f)
	e.sentTo(f, 1)
	if got := f.got(); !strings.Contains(got[0], "still down") {
		t.Errorf("sent %q", got[0])
	}
}

func TestBackoff(t *testing.T) {
	plain, limit := errors.New("x"), error(&discord.RateLimitError{RetryAfter: time.Hour})
	for _, tc := range []struct {
		failed int
		err    error
		want   time.Duration
	}{
		{1, plain, 5 * time.Second}, {2, plain, 10 * time.Second}, {6, plain, 160 * time.Second},
		{7, plain, 5 * time.Minute}, {1000, plain, 5 * time.Minute}, {1, limit, time.Hour},
	} {
		if got := backoff(5*time.Second, tc.failed, tc.err); got != tc.want {
			t.Errorf("backoff(%d, %v) = %s, want %s", tc.failed, tc.err, got, tc.want)
		}
	}
}
