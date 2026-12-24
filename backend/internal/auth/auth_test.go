package auth

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"uptime-monitor/config"
)

const (
	testEmail    = "me@example.com"
	testPassword = "correct horse"
	testSecret   = "0123456789abcdef0123456789abcdef"
)

// fakeLimiter allows limit attempts, then blocks.
type fakeLimiter struct{ count, limit int }

func (f *fakeLimiter) Attempt(context.Context) (time.Duration, error) {
	f.count++
	if f.count > f.limit {
		return 90 * time.Second, nil
	}
	return 0, nil
}

func (f *fakeLimiter) Reset(context.Context) error {
	f.count = 0
	return nil
}

func newTestAuth(t *testing.T) (*Auth, *fakeLimiter) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost) // fast
	if err != nil {
		t.Fatal(err)
	}
	l := &fakeLimiter{limit: 3}
	return New(&config.Auth{Email: testEmail, PasswordHash: string(hash), JWTSecret: testSecret}, l), l
}

func TestVerifyRefusesBadTokens(t *testing.T) {
	a, _ := newTestAuth(t)
	now := time.Now()
	sign := func(m jwt.SigningMethod, key any, c jwt.RegisteredClaims) string {
		t.Helper()
		s, err := jwt.NewWithClaims(m, c).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	valid := jwt.RegisteredClaims{Subject: testEmail, ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}
	expired := jwt.RegisteredClaims{Subject: testEmail, ExpiresAt: jwt.NewNumericDate(now.Add(-time.Hour))}
	otherUser := jwt.RegisteredClaims{Subject: "old@example.com", ExpiresAt: valid.ExpiresAt}
	hs, secret := jwt.SigningMethodHS256, []byte(testSecret)

	for _, tc := range []struct {
		name, token string
		ok          bool
	}{
		{"valid", sign(hs, secret, valid), true},
		{"expired", sign(hs, secret, expired), false},
		{"no expiry", sign(hs, secret, jwt.RegisteredClaims{Subject: testEmail}), false},
		{"another user", sign(hs, secret, otherUser), false},
		{"wrong secret", sign(hs, []byte("another secret"), valid), false},
		{"unsigned", sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid), false},
		{"another algorithm", sign(jwt.SigningMethodHS512, secret, valid), false},
		{"garbage", "abc", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := a.verify(tc.token); (err == nil) != tc.ok {
				t.Errorf("verify() error = %v, want ok = %v", err, tc.ok)
			}
		})
	}
}

func TestHashPassword(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Error("a 5-character password was accepted")
	}
	hash, err := HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(testPassword)); err != nil {
		t.Errorf("the hash doesn't match its password: %v", err)
	}
}
