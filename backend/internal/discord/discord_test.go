package discord

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSend(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.String() + " " + string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	w, err := New(srv.URL + "/api/webhooks/1/secret?thread_id=7")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Send(t.Context(), "hi"); err != nil {
		t.Fatal(err)
	}
	want := `POST /api/webhooks/1/secret?thread_id=7&wait=true {"allowed_mentions":{"parse":[]},"content":"hi","flags":4}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestSendErrors(t *testing.T) {
	for _, tc := range []struct {
		name       string
		answer     http.HandlerFunc
		retryAfter time.Duration // 0: not a rate limit
		rejected   bool
	}{
		{"rate limit", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(429)
			_ = json.NewEncoder(w).Encode(map[string]any{"retry_after": 1.5})
		}, 1500 * time.Millisecond, false},
		{"rate limit by Cloudflare", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(429)
			_, _ = w.Write([]byte("<html>"))
		}, time.Minute, false},
		{"bad request", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(400) }, 0, true},
		{"webhook deleted", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) }, 0, false},
		{"redirect", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/x", 307) }, 0, false},
		{"hang up", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.answer)
			defer srv.Close()
			w, err := New(srv.URL + "/api/webhooks/1/secret")
			if err != nil {
				t.Fatal(err)
			}
			err = w.Send(t.Context(), "hi")
			if err == nil {
				t.Fatal("want an error")
			}
			if strings.Contains(err.Error(), "secret") {
				t.Errorf("the error shows the webhook URL: %v", err)
			}
			var limit *RateLimitError
			if errors.As(err, &limit) != (tc.retryAfter > 0) || limit != nil && limit.RetryAfter != tc.retryAfter {
				t.Errorf("got %v, want retry after %s", err, tc.retryAfter)
			}
			if errors.Is(err, ErrRejected) != tc.rejected {
				t.Errorf("got %v, rejected should be %v", err, tc.rejected)
			}
		})
	}
}

func TestNewHidesTheURL(t *testing.T) {
	for _, u := range []string{"secret", "https://discord.com/%zz/secret", "ftp://x/secret", "https:///secret"} {
		if _, err := New(u); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("New(%q) = %v", u, err)
		}
	}
}

func TestEscape(t *testing.T) {
	got := Escape("# *My* `site`\n@everyone <@123> [a](https://x_y)")
	want := "\\# \\*My\\* \\`site\\` \\@everyone \\<\\@123\\> \\[a\\]\\(https\\://x\\_y\\)"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
