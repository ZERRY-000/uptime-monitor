package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

func newTestServer(t *testing.T) (*echo.Echo, *fakeLimiter) {
	a, l := newTestAuth(t)
	e := echo.New()
	e.POST("/auth/login", a.LoginHandler)
	e.POST("/auth/logout", a.LogoutHandler)
	e.GET("/auth/me", a.MeHandler, a.Require)
	return e, l
}

func do(e *echo.Echo, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

const goodLogin = `{"email":" Me@Example.com ","password":"` + testPassword + `"}`

func TestLoginMeLogout(t *testing.T) {
	e, _ := newTestServer(t)

	if rec := do(e, http.MethodGet, "/auth/me", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("me without a cookie = %d, want 401", rec.Code)
	}

	rec := do(e, http.MethodPost, "/auth/login", goodLogin)
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) != 1 {
		t.Fatalf("login = %d with %d cookies, want 200 with 1", rec.Code, len(rec.Result().Cookies()))
	}
	cookie := rec.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie must be HttpOnly, Secure and SameSite=Strict, got %v", cookie)
	}

	rec = do(e, http.MethodGet, "/auth/me", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), testEmail) {
		t.Errorf("me = %d %s, want 200 with %s", rec.Code, rec.Body, testEmail)
	}

	rec = do(e, http.MethodPost, "/auth/logout", "", cookie)
	if rec.Code != http.StatusNoContent {
		t.Errorf("logout = %d, want 204", rec.Code)
	}
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].Name != cookie.Name || c[0].Path != cookie.Path || c[0].MaxAge >= 0 {
		t.Errorf("logout must delete the login cookie, got %v", c)
	}
}

func TestLoginRefused(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"wrong password", `{"email":"me@example.com","password":"nope"}`, http.StatusUnauthorized},
		{"wrong email", `{"email":"you@example.com","password":"` + testPassword + `"}`, http.StatusUnauthorized},
		{"no password", `{"email":"me@example.com"}`, http.StatusBadRequest},
		{"not JSON", `hello`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := newTestServer(t)
			rec := do(e, http.MethodPost, "/auth/login", tc.body)
			if rec.Code != tc.want || len(rec.Result().Cookies()) != 0 {
				t.Errorf("login = %d with %d cookies, want %d with none", rec.Code, len(rec.Result().Cookies()), tc.want)
			}
		})
	}
}

func TestLoginLimit(t *testing.T) {
	e, l := newTestServer(t)
	const bad = `{"email":"me@example.com","password":"nope"}`

	// a good login clears the failures before it
	do(e, http.MethodPost, "/auth/login", bad)
	do(e, http.MethodPost, "/auth/login", goodLogin)
	if l.count != 0 {
		t.Fatalf("attempts after a good login = %d, want 0", l.count)
	}

	for range l.limit {
		do(e, http.MethodPost, "/auth/login", bad)
	}
	// over the limit even the right password is refused, so guessing on tells nothing
	rec := do(e, http.MethodPost, "/auth/login", goodLogin)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "90" {
		t.Errorf("login = %d, Retry-After %q; want 429, 90", rec.Code, rec.Header().Get("Retry-After"))
	}
}
