package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
)

// These tests run the endpoints against a real Postgres, without the login. They need
// TEST_DATABASE_URL and are skipped without it. Each test migrates a schema of its own and
// drops it afterwards, so pointing it at the dev database is safe.

type api struct {
	t  *testing.T
	db *pgxpool.Pool
	e  *echo.Echo
}

func newAPI(t *testing.T) *api {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	a := &api{t: t, db: db, e: echo.New()}
	a.exec(`CREATE SCHEMA ` + schema)
	t.Cleanup(func() { a.exec(`DROP SCHEMA ` + schema + ` CASCADE`) }) // runs before db.Close

	files, _ := filepath.Glob("../../migrations/*.up.sql") // sorted by name
	if len(files) == 0 {
		t.Fatal("no migrations found")
	}
	for _, f := range files {
		sql, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		a.exec(string(sql))
	}
	NewHandler(NewService(NewRepository(db))).Register(a.e.Group(""))
	return a
}

func (a *api) exec(sql string, args ...any) {
	a.t.Helper()
	if _, err := a.db.Exec(context.Background(), sql, args...); err != nil {
		a.t.Fatalf("%v\n%s", err, sql)
	}
}

// call sends a request, checks the status and decodes the answer into a T.
func call[T any](a *api, method, path, body string, want int) T {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.e.ServeHTTP(rec, req)
	if rec.Code != want {
		a.t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body, want)
	}
	var out T
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			a.t.Fatal(err)
		}
	}
	return out
}

func (a *api) create(name string) Monitor {
	a.t.Helper()
	return call[Monitor](a, "POST", "/monitors", fmt.Sprintf(`{"name":%q,"url":"https://example.com"}`, name), 201)
}

// check adds a result from ago; latency < 0 means no answer.
func (a *api) check(m Monitor, ago time.Duration, up bool, latency int) {
	a.t.Helper()
	a.exec(`INSERT INTO checks (id, monitor_id, scheduled_at, checked_at, is_up, latency_ms)
		VALUES ($1, $2, now() - $3::interval, now() - $3::interval, $4, NULLIF($5, -1))`,
		uuid.New(), m.ID, ago, up, latency)
}

// notDue moves the next check an hour away; isDue tells whether something made it due again.
func (a *api) notDue(m Monitor) {
	a.t.Helper()
	a.exec(`UPDATE monitors SET next_check_at = now() + interval '1 hour' WHERE id = $1`, m.ID)
}

func (a *api) isDue(m Monitor) (due bool) {
	a.t.Helper()
	if err := a.db.QueryRow(context.Background(),
		`SELECT next_check_at <= now() FROM monitors WHERE id = $1`, m.ID).Scan(&due); err != nil {
		a.t.Fatal(err)
	}
	return due
}

func TestCreateListDelete(t *testing.T) {
	a := newAPI(t)
	if got := call[[]Monitor](a, "GET", "/monitors", "", 200); got == nil || len(got) != 0 {
		t.Fatalf("empty list = %v, want [] (not null)", got)
	}

	m := a.create("Web")
	want := Settings{"Web", "https://example.com", 60, 10000, 200}
	if m.Settings != want || m.State != StateNoData || m.Uptime24h != nil || m.LastCheckedAt != nil {
		t.Errorf("created = %+v", m)
	}
	if !a.isDue(m) {
		t.Error("a new monitor must be due right away")
	}
	other := a.create("Other")
	if got := call[[]Monitor](a, "GET", "/monitors", "", 200); len(got) != 2 || got[0].ID != m.ID {
		t.Errorf("list = %+v, want Web then Other", got)
	}

	path := "/monitors/" + m.ID.String()
	call[any](a, "DELETE", path, "", 204)
	if got := call[[]Monitor](a, "GET", "/monitors", "", 200); len(got) != 1 || got[0].ID != other.ID {
		t.Errorf("list after delete = %+v, want only Other", got)
	}
	// a deleted monitor is gone for every endpoint, but its row stays
	for _, r := range [][2]string{{"GET", ""}, {"DELETE", ""}, {"POST", "/pause"}, {"POST", "/resume"}, {"GET", "/checks"}, {"GET", "/incidents"}} {
		call[any](a, r[0], path+r[1], "", 404)
	}
	call[any](a, "PUT", path, `{"name":"x","url":"https://x.com","interval_seconds":60,"timeout_ms":1000,"expected_status":200}`, 404)
	var rows int
	if err := a.db.QueryRow(context.Background(), `SELECT count(*) FROM monitors`).Scan(&rows); err != nil || rows != 2 {
		t.Errorf("rows = %d (%v), want 2", rows, err)
	}
}

func TestBadRequests(t *testing.T) {
	a := newAPI(t)
	path := "/monitors/" + a.create("Web").ID.String()
	for _, r := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/monitors", `{"name":"x","url":"nope"}`, 400},
		{"POST", "/monitors", `not json`, 400},
		{"PUT", path, `{"name":"only a name"}`, 400}, // PUT needs every field
		{"GET", path + "/checks?hours=0", "", 400},
		{"GET", path + "/checks?hours=721", "", 400},
		{"GET", path + "/checks?hours=abc", "", 400},
		{"GET", "/monitors/not-a-uuid", "", 404},
	} {
		call[any](a, r.method, r.path, r.body, r.want)
	}
}

func TestUpdateSchedule(t *testing.T) {
	a := newAPI(t)
	m := a.create("Web")
	put := func(name, url string, interval int) Monitor {
		return call[Monitor](a, "PUT", "/monitors/"+m.ID.String(), fmt.Sprintf(
			`{"name":%q,"url":%q,"interval_seconds":%d,"timeout_ms":5000,"expected_status":204}`, name, url, interval), 200)
	}

	a.notDue(m)
	if got := put("New name", m.URL, 60); got.Name != "New name" || got.TimeoutMS != 5000 || got.ExpectedStatus != 204 {
		t.Errorf("updated = %+v", got)
	}
	if a.isDue(m) {
		t.Error("changing only the name, timeout and status must not make it due")
	}
	put("New name", "https://example.org", 60)
	if !a.isDue(m) {
		t.Error("changing the URL must make it due")
	}
	a.notDue(m)
	put("New name", "https://example.org", 120)
	if !a.isDue(m) {
		t.Error("changing the interval must make it due")
	}
}

func TestPauseResume(t *testing.T) {
	a := newAPI(t)
	m := a.create("Web")
	path := "/monitors/" + m.ID.String()
	a.notDue(m)
	if got := call[Monitor](a, "POST", path+"/resume", "", 200); got.State != StateNoData || a.isDue(m) {
		t.Error("resuming a monitor that isn't paused must change nothing")
	}
	if got := call[Monitor](a, "POST", path+"/pause", "", 200); got.State != StatePaused || a.isDue(m) {
		t.Errorf("paused: state %s, due %v", got.State, a.isDue(m))
	}
	if got := call[Monitor](a, "POST", path+"/resume", "", 200); got.State != StateNoData || !a.isDue(m) {
		t.Errorf("resumed: state %s, due %v; want no_data, true", got.State, a.isDue(m))
	}
}

func TestSummary(t *testing.T) {
	a := newAPI(t)
	m, quiet := a.create("Web"), a.create("Quiet")
	get := func(m Monitor) Monitor { return call[Monitor](a, "GET", "/monitors/"+m.ID.String(), "", 200) }

	// 24 h: 3 of 4 up. 30 days: 3 of 6. The 31-day-old one counts nowhere.
	a.check(m, time.Minute, true, 120)
	a.check(m, 2*time.Minute, true, 100)
	a.check(m, 3*time.Minute, false, -1)
	a.check(m, 23*time.Hour, true, 100)
	a.check(m, 25*time.Hour, false, -1)
	a.check(m, 29*24*time.Hour, false, -1)
	a.check(m, 31*24*time.Hour, true, 100)

	got := get(m)
	if got.State != StateUp || got.LastCheckedAt == nil {
		t.Errorf("state = %s, last check %v; want up", got.State, got.LastCheckedAt)
	}
	if got.Uptime24h == nil || *got.Uptime24h != 75 || got.Uptime30d == nil || *got.Uptime30d != 50 {
		t.Errorf("uptime = %v, %v; want 75, 50", got.Uptime24h, got.Uptime30d)
	}
	if got.LastLatencyMS == nil || *got.LastLatencyMS != 120 {
		t.Errorf("last latency = %v, want 120", got.LastLatencyMS)
	}
	if q := get(quiet); q.State != StateNoData || q.Uptime30d != nil {
		t.Errorf("another monitor's checks leaked in: %+v", q)
	}

	// a failed check alone isn't "down"; an open incident is
	a.check(m, 0, false, -1)
	if got := get(m); got.State != StateUp || got.LastLatencyMS != nil {
		t.Errorf("after one failure: %s, latency %v; want up, null", got.State, got.LastLatencyMS)
	}
	a.exec(`INSERT INTO incidents (id, monitor_id, cause, started_at, resolved_at) VALUES
		($1, $3, 'old', now() - interval '2 days', now() - interval '1 day'),
		($2, $3, 'timeout', now(), NULL)`, uuid.New(), uuid.New(), m.ID)
	if got := get(m); got.State != StateDown || got.DownSince == nil {
		t.Errorf("with an open incident: %s, since %v; want down", got.State, got.DownSince)
	}
	is := call[[]Incident](a, "GET", "/monitors/"+m.ID.String()+"/incidents", "", 200)
	if len(is) != 2 || is[0].Cause != "timeout" || is[0].ResolvedAt != nil || is[1].ResolvedAt == nil {
		t.Errorf("incidents = %+v, want the open one first", is)
	}
	if got := call[Monitor](a, "POST", "/monitors/"+m.ID.String()+"/pause", "", 200); got.State != StatePaused {
		t.Errorf("paused while down = %s, want paused", got.State)
	}
}

func TestHistory(t *testing.T) {
	a := newAPI(t)
	m := a.create("Web")
	path := "/monitors/" + m.ID.String() + "/checks"
	if h := call[History](a, "GET", path, "", 200); h.Hours != 24 || h.BucketSeconds != 300 || h.Points == nil || len(h.Points) != 0 {
		t.Errorf("empty history = %+v", h)
	}

	// three checks inside one 5-minute bucket, about an hour ago, and one outside the 24 hours
	insert := `INSERT INTO checks (id, monitor_id, scheduled_at, checked_at, is_up, latency_ms)
		SELECT $1, $2, t, t, $4, $5::int FROM (
			SELECT date_bin('5 minutes', now() - interval '1 hour', TIMESTAMPTZ '2000-01-01 00:00:00Z') + $3::interval AS t) x`
	a.exec(insert, uuid.New(), m.ID, 0*time.Second, true, 100)
	a.exec(insert, uuid.New(), m.ID, 60*time.Second, true, 300)
	a.exec(insert, uuid.New(), m.ID, 120*time.Second, false, 900) // failed: not in the latency
	a.check(m, 25*time.Hour, true, 100)

	h := call[History](a, "GET", path+"?hours=24", "", 200)
	if len(h.Points) != 1 {
		t.Fatalf("points = %+v, want 1", h.Points)
	}
	p := h.Points[0]
	if p.Checks != 3 || p.Failures != 1 || p.AvgLatencyMS == nil || *p.AvgLatencyMS != 200 || p.MaxLatencyMS == nil || *p.MaxLatencyMS != 300 {
		t.Errorf("point = %+v, want 3 checks, 1 failure, avg 200, max 300", p)
	}
	if p.Time.Unix()%300 != 0 {
		t.Errorf("time = %v, want the start of a 5-minute stretch", p.Time)
	}
	if h := call[History](a, "GET", path+"?hours=720", "", 200); len(h.Points) != 2 {
		t.Errorf("30 days = %d points, want 2", len(h.Points))
	}
}
