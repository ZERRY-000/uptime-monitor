// Package probe checks one URL: is it up, how fast, and if not, why.
package probe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const (
	maxRedirects   = 5
	maxHeaderBytes = 64 << 10
	maxErrorLength = 200
)

type Result struct {
	Up      bool
	Status  int // 0: no HTTP answer
	Latency time.Duration
	Error   string // why it is not up
}

type Prober struct {
	transport *http.Transport
}

// New returns a Prober that connects only to IPs that allow accepts: IsPublic, except in tests.
func New(allow func(netip.Addr) bool) *Prober {
	dialer := &net.Dialer{Control: guard(allow)}
	return &Prober{&http.Transport{
		// No Proxy: through a proxy the guard would see the proxy's IP, not the site's.
		DialContext:            dialer.DialContext,
		DisableKeepAlives:      true, // every check connects anew, like a new visitor
		MaxResponseHeaderBytes: maxHeaderBytes,
	}}
}

// Check sends one GET and follows redirects. The site is up if the last answer has the expected
// status. The latency runs until that answer's headers arrive.
func (p *Prober) Check(ctx context.Context, rawURL string, timeout time.Duration, expected int) Result {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil || !isHTTP(req.URL) {
		return Result{Error: "not a valid http or https URL"}
	}
	req.Header.Set("User-Agent", "uptime-monitor/1.0")

	client := http.Client{Transport: p.transport, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		switch {
		case next.Response.StatusCode == expected:
			return http.ErrUseLastResponse // the redirect itself is what the monitor waits for
		case len(via) > maxRedirects:
			return fmt.Errorf("more than %d redirects", maxRedirects)
		case !isHTTP(next.URL):
			return errors.New("redirect to something other than http or https")
		}
		return nil
	}}

	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Result{Error: fmt.Sprintf("no answer within %s", timeout)}
		}
		return Result{Error: describe(err)}
	}
	_ = resp.Body.Close() // the status is enough, so an endless body can't hurt

	r := Result{Up: resp.StatusCode == expected, Status: resp.StatusCode, Latency: latency}
	if !r.Up {
		r.Error = fmt.Sprintf("status %d, expected %d", resp.StatusCode, expected)
	}
	return r
}

func isHTTP(u *url.URL) bool {
	return (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

// describe makes a short text of err that Postgres accepts.
func describe(err error) string {
	if errors.Is(err, errNotPublic) {
		return errNotPublic.Error()
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return "DNS lookup failed: " + clean(dns.Err)
	}
	// url.Error repeats the whole URL, which can hold a token
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	return clean(err.Error())
}

// clean keeps text from the site from breaking the INSERT: Postgres refuses invalid UTF-8 and
// NUL, and a job that can never be saved would be retried forever.
func clean(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "?"), "\x00", "")
	if r := []rune(s); len(r) > maxErrorLength {
		s = string(r[:maxErrorLength]) + "…"
	}
	return s
}
