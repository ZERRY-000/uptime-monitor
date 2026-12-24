package monitor

import (
	"strings"
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Settings)
		field  string // the field the error is about; "" = valid
	}{
		{"valid", func(*Settings) {}, ""},
		{"thai name, 100 characters", func(s *Settings) { s.Name = strings.Repeat("ก", 100) }, ""},
		{"http with a port and query", func(s *Settings) { s.URL = "http://localhost:8080/a?b=c" }, ""},
		{"lowest numbers", func(s *Settings) { s.IntervalSeconds, s.TimeoutMS, s.ExpectedStatus = 30, 100, 100 }, ""},
		{"highest numbers", func(s *Settings) { s.IntervalSeconds, s.TimeoutMS, s.ExpectedStatus = 86400, 30000, 599 }, ""},
		{"blank name", func(s *Settings) { s.Name = "  " }, "name"},
		{"long name", func(s *Settings) { s.Name = strings.Repeat("ก", 101) }, "name"},
		{"NUL in the name", func(s *Settings) { s.Name = "a\x00b" }, "name"},
		{"no scheme", func(s *Settings) { s.URL = "example.com" }, "url"},
		{"other scheme", func(s *Settings) { s.URL = "ftp://example.com" }, "url"},
		{"no host", func(s *Settings) { s.URL = "https://" }, "url"},
		{"port without a host", func(s *Settings) { s.URL = "https://:443" }, "url"},
		{"password in the url", func(s *Settings) { s.URL = "https://me:pw@example.com" }, "url"},
		{"long url", func(s *Settings) { s.URL = "https://example.com/" + strings.Repeat("a", 2048) }, "url"},
		{"interval too short", func(s *Settings) { s.IntervalSeconds = 29 }, "interval_seconds"},
		{"interval too long", func(s *Settings) { s.IntervalSeconds = 86401 }, "interval_seconds"},
		{"timeout too long", func(s *Settings) { s.TimeoutMS = 30001 }, "timeout_ms"},
		{"impossible status", func(s *Settings) { s.ExpectedStatus = 600 }, "expected_status"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := Settings{Name: "Web", URL: "https://example.com", IntervalSeconds: 60, TimeoutMS: 10000, ExpectedStatus: 200}
			tc.change(&s)
			_, err := validate(s)
			if tc.field == "" {
				if err != nil {
					t.Fatalf("validate() error = %v", err)
				}
				return
			}
			if err == nil || !strings.HasPrefix(err.Error(), tc.field) {
				t.Fatalf("validate() error = %v, want one about %s", err, tc.field)
			}
		})
	}
}

func TestBucketKeepsGraphSmall(t *testing.T) {
	for hours := 1; hours <= maxHours; hours++ {
		if n := time.Duration(hours) * time.Hour / bucketFor(hours); n > 360 {
			t.Fatalf("%d hours = %d points, want 360 at most", hours, n)
		}
	}
}
