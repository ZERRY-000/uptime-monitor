package router

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"uptime-monitor/internal/auth"
	"uptime-monitor/internal/monitor"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func TestHealthRoutes(t *testing.T) {
	down := errors.New("down")
	for _, tc := range []struct {
		name, path string
		err        error
		want       int
	}{
		{"healthz", "/healthz", nil, http.StatusOK},
		{"healthz ignores dependencies", "/healthz", down, http.StatusOK},
		{"readyz", "/readyz", nil, http.StatusOK},
		{"readyz with a dependency down", "/readyz", down, http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			New(fakePinger{tc.err}, &auth.Auth{}, monitor.NewHandler(nil)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != tc.want {
				t.Errorf("GET %s = %d, want %d", tc.path, rec.Code, tc.want)
			}
		})
	}
}

func TestPrivateRoutesNeedLogin(t *testing.T) {
	for _, path := range []string{"/auth/me", "/monitors", "/no-such-page"} {
		rec := httptest.NewRecorder()
		New(fakePinger{}, &auth.Auth{}, monitor.NewHandler(nil)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s without a login = %d, want 401", path, rec.Code)
		}
	}
}
