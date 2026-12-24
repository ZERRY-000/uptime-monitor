// Package discord sends messages to a Discord webhook.
package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	maxRetryAfter = 24 * time.Hour
	suppressLinks = 1 << 2 // message flag: no link previews
)

// ErrRejected means Discord doesn't accept this message; sending it again won't help much.
var ErrRejected = errors.New("discord rejected the message (400)")

// RateLimitError means Discord wants no more requests for a while.
type RateLimitError struct{ RetryAfter time.Duration }

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("discord rate limit, retry after %s", e.RetryAfter)
}

// Webhook holds the URL. Anyone who has it can post to the channel, so no error from this
// package may contain it.
type Webhook struct {
	url    string
	client *http.Client
}

func New(webhookURL string) (*Webhook, error) {
	u, err := url.Parse(webhookURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		// not err: it repeats the URL
		return nil, errors.New("DISCORD_WEBHOOK_URL is not a valid URL")
	}
	q := u.Query()
	q.Set("wait", "true") // answer only once the message is really stored
	u.RawQuery = q.Encode()
	return &Webhook{u.String(), &http.Client{
		// a webhook doesn't redirect, and following one could hand the URL to someone else
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// Send posts text, which may contain markdown. ctx sets the time limit. Put anything from outside through Escape first.
func (w *Webhook) Send(ctx context.Context, text string) error {
	body, err := json.Marshal(map[string]any{
		"content":          text,
		"flags":            suppressLinks,
		"allowed_mentions": map[string]any{"parse": []string{}}, // @everyone in a name pings nobody
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url, bytes.NewReader(body))
	if err != nil {
		return errors.New("build discord request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.client.Do(req)
	if err != nil {
		// url.Error prints the whole URL; keep only the reason inside it
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("discord: %w", err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode/100 == 2:
		return nil
	case resp.StatusCode == http.StatusTooManyRequests:
		return &RateLimitError{retryAfter(resp)}
	case resp.StatusCode == http.StatusBadRequest:
		return ErrRejected
	default:
		return fmt.Errorf("discord answered %d", resp.StatusCode)
	}
}

// retryAfter reads the wait in seconds: from the JSON body, else from the header, which is all
// there is when the 429 comes from Cloudflare in front of Discord.
func retryAfter(resp *http.Response) time.Duration {
	var body struct {
		RetryAfter float64 `json:"retry_after"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4<<10)).Decode(&body)
	seconds := body.RetryAfter
	if seconds <= 0 {
		seconds, _ = strconv.ParseFloat(resp.Header.Get("Retry-After"), 64)
	}
	if !(seconds > 0) { // also true for NaN
		return 0
	}
	return time.Duration(min(seconds, maxRetryAfter.Seconds()) * float64(time.Second))
}

var escaper = func() *strings.Replacer {
	var pairs []string
	for _, c := range "\\*_~`|<>[]()#-:@" {
		pairs = append(pairs, string(c), "\\"+string(c))
	}
	return strings.NewReplacer(pairs...)
}()

// Escape makes Discord show s as plain text on one line, without markdown or mentions.
func Escape(s string) string {
	return escaper.Replace(strings.Join(strings.Fields(s), " "))
}
