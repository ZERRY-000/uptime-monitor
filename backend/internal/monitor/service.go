package monitor

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	defaultHours = 24
	maxHours     = 30 * 24 // checks older than 30 days are deleted

	maxIncidents = 100
)

// ValidationError is the user's mistake; its text is safe to show.
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo} }

func (s *Service) List(ctx context.Context) ([]Monitor, error) { return s.repo.List(ctx) }

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Monitor, error) { return s.repo.Get(ctx, id) }

func (s *Service) Create(ctx context.Context, in Settings) (Monitor, error) {
	in, err := validate(in)
	if err != nil {
		return Monitor{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Monitor{}, err
	}
	if err := s.repo.Create(ctx, id, in); err != nil {
		return Monitor{}, err
	}
	return s.repo.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, in Settings) (Monitor, error) {
	in, err := validate(in)
	if err != nil {
		return Monitor{}, err
	}
	if err := s.repo.Update(ctx, id, in); err != nil {
		return Monitor{}, err
	}
	return s.repo.Get(ctx, id)
}

func (s *Service) SetPaused(ctx context.Context, id uuid.UUID, paused bool) (Monitor, error) {
	if err := s.repo.SetPaused(ctx, id, paused); err != nil {
		return Monitor{}, err
	}
	return s.repo.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error { return s.repo.Delete(ctx, id) }

// History returns the checks of the last hours, grouped so the graph gets at most about 360 points.
func (s *Service) History(ctx context.Context, id uuid.UUID, hours int) (History, error) {
	if hours < 1 || hours > maxHours {
		return History{}, ValidationError(fmt.Sprintf("hours must be 1 to %d", maxHours))
	}
	if err := s.repo.Exists(ctx, id); err != nil {
		return History{}, err
	}
	bucket := bucketFor(hours)
	points, err := s.repo.Points(ctx, id, time.Duration(hours)*time.Hour, bucket)
	return History{Hours: hours, BucketSeconds: int(bucket.Seconds()), Points: points}, err
}

func (s *Service) Incidents(ctx context.Context, id uuid.UUID) ([]Incident, error) {
	if err := s.repo.Exists(ctx, id); err != nil {
		return nil, err
	}
	return s.repo.Incidents(ctx, id, maxIncidents)
}

func bucketFor(hours int) time.Duration {
	switch {
	case hours <= 6:
		return time.Minute
	case hours <= 24:
		return 5 * time.Minute
	case hours <= 72:
		return 15 * time.Minute
	case hours <= 14*24:
		return time.Hour
	default:
		return 2 * time.Hour
	}
}

// validate trims the text and applies the same limits as the CHECKs in migration 000001, so
// a mistake gets a clear 400 instead of a database error.
func validate(in Settings) (Settings, error) {
	in.Name, in.URL = strings.TrimSpace(in.Name), strings.TrimSpace(in.URL)
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 100 || strings.ContainsFunc(in.Name, unicode.IsControl) {
		return in, ValidationError("name must be 1 to 100 characters, on one line")
	}
	if err := validateURL(in.URL); err != nil {
		return in, err
	}
	for _, f := range []struct {
		name               string
		v, atLeast, atMost int
	}{
		{"interval_seconds", in.IntervalSeconds, 30, 86400},
		{"timeout_ms", in.TimeoutMS, 100, 30000},
		{"expected_status", in.ExpectedStatus, 100, 599},
	} {
		if f.v < f.atLeast || f.v > f.atMost {
			return in, ValidationError(fmt.Sprintf("%s must be %d to %d", f.name, f.atLeast, f.atMost))
		}
	}
	return in, nil
}

// validateURL checks the form only. Private IPs are the worker's job, when it connects: a name
// that points somewhere harmless now can point inside the network later.
func validateURL(s string) error {
	if utf8.RuneCountInString(s) > 2048 {
		return ValidationError("url must be at most 2048 characters")
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return ValidationError("url must be a full http:// or https:// address")
	}
	if u.User != nil {
		return ValidationError("url must not contain a username or password")
	}
	return nil
}
