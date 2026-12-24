package probe

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestIsPublic(t *testing.T) {
	for ip, want := range map[string]bool{
		"1.1.1.1": true, "8.8.8.8": true, "172.15.0.1": true, "172.32.0.1": true, "100.128.0.1": true,
		"2606:4700:4700::1111": true, "::ffff:8.8.8.8": true,

		"127.0.0.1": false, "127.9.9.9": false, "::1": false, // loopback
		"0.0.0.0": false, "0.1.2.3": false, "::": false, // unspecified
		"10.0.0.1": false, "172.16.0.1": false, "172.31.255.255": false, "192.168.1.1": false, "fd00:ec2::254": false, // private
		"169.254.169.254": false, "fe80::1": false, "fe80::1%eth0": false, // link-local
		"224.0.0.1": false, "239.1.1.1": false, "ff02::1": false, "ff0e::1": false, // multicast
		"100.64.0.1": false, "192.0.0.1": false, "192.0.2.1": false, "192.88.99.1": false, "198.18.0.1": false,
		"198.19.0.1": false, "198.51.100.1": false, "203.0.113.1": false, "240.0.0.1": false, "255.255.255.255": false,
		"2001::1": false, "2001:db8::1": false, "2002:7f00:1::": false, "3fff::1": false,
		"::ffff:127.0.0.1": false, "::ffff:10.0.0.1": false, "::ffff:169.254.169.254": false, // IPv4 in IPv6
		"::127.0.0.1": false, "64:ff9b::7f00:1": false, "64:ff9b:1::1": false, "fec0::1": false, "100::1": false, "5f00::1": false,
	} {
		if got := IsPublic(netip.MustParseAddr(ip)); got != want {
			t.Errorf("IsPublic(%s) = %v, want %v", ip, got, want)
		}
	}
}

func allowAll(netip.Addr) bool { return true }

func site(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

// The real rule must stop every way of writing "this machine" before the server sees a request.
func TestCheckRefusesPrivate(t *testing.T) {
	// a proxy from the environment would make the connection for us, past the guard
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	u := site(t, func(http.ResponseWriter, *http.Request) { t.Error("the request got through") })
	port := u[strings.LastIndex(u, ":"):]
	for _, host := range []string{"127.0.0.1", "localhost", "[::1]", "[::ffff:127.0.0.1]", "0.0.0.0"} {
		if r := New(IsPublic).Check(t.Context(), "http://"+host+port, 5*time.Second, 200); r.Up || r.Error != errNotPublic.Error() {
			t.Errorf("%s: %+v", host, r)
		}
	}
}

func TestCheckRefusesPrivateAfterRedirect(t *testing.T) {
	inside := site(t, func(http.ResponseWriter, *http.Request) { t.Error("the redirect was followed") })
	outside := site(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, inside, http.StatusFound) })
	// both are on 127.0.0.1, so play a public site by allowing the first connection only
	first := true
	p := New(func(netip.Addr) bool { ok := first; first = false; return ok })
	if r := p.Check(t.Context(), outside, 5*time.Second, 200); r.Up || r.Error != errNotPublic.Error() {
		t.Errorf("%+v", r)
	}
}

func TestCheck(t *testing.T) {
	stop := make(chan struct{})
	u := site(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok", "/final":
		case "/500":
			w.WriteHeader(500)
		case "/slow":
			select {
			case <-stop:
			case <-r.Context().Done():
			}
		case "/endless":
			for r.Context().Err() == nil {
				if _, err := w.Write(make([]byte, 32<<10)); err != nil {
					return
				}
			}
		case "/redirect":
			http.Redirect(w, r, "/final", http.StatusMovedPermanently)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/ftp":
			http.Redirect(w, r, "ftp://example.com/", http.StatusFound)
		case "/headers":
			w.Header().Set("X-Big", strings.Repeat("x", 2*maxHeaderBytes))
		case "/hangup":
			panic(http.ErrAbortHandler)
		}
	})
	t.Cleanup(func() { close(stop) })

	for _, tc := range []struct {
		url      string
		expected int
		up       bool
		status   int
		err      string // part of it
	}{
		{u + "/ok", 200, true, 200, ""},
		{u + "/500", 200, false, 500, "status 500, expected 200"},
		{u + "/500", 500, true, 500, ""},
		{u + "/slow", 200, false, 0, "no answer within 300ms"},
		{u + "/endless", 200, true, 200, ""},
		{u + "/redirect", 200, true, 200, ""},
		{u + "/redirect", 301, true, 301, ""},
		{u + "/loop", 200, false, 0, "more than 5 redirects"},
		{u + "/ftp", 200, false, 0, "redirect to something other than http"},
		{u + "/headers", 200, false, 0, "header"},
		{u + "/hangup?token=secret", 200, false, 0, "EOF"},
		{"ftp://example.com", 200, false, 0, "not a valid http"},
		{"http://", 200, false, 0, "not a valid http"},
		{"http://nope.invalid?token=secret", 200, false, 0, ""},
	} {
		r := New(allowAll).Check(t.Context(), tc.url, 300*time.Millisecond, tc.expected)
		if r.Up != tc.up || r.Status != tc.status || !strings.Contains(r.Error, tc.err) || r.Up != (r.Error == "") {
			t.Errorf("%s: %+v, want %+v", tc.url, r, tc)
		}
		if strings.Contains(r.Error, "secret") {
			t.Errorf("%s: the error repeats the URL: %s", tc.url, r.Error)
		}
	}
}

func TestClean(t *testing.T) {
	got := clean("a\x00b\xff" + strings.Repeat("ก", 500))
	if !strings.HasPrefix(got, "ab?ก") || !utf8.ValidString(got) || utf8.RuneCountInString(got) != maxErrorLength+1 {
		t.Errorf("clean() = %q", got)
	}
}
