// Package auth logs in the API's single user, whose credentials come from env.
package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"uptime-monitor/config"
)

// TokenTTL is how long a login lasts, for both the JWT and its cookie.
const TokenTTL = 24 * time.Hour

const hashCost = 12 // bcrypt: about 0.2 s per guess

// ErrInvalidCredentials covers both a wrong email and a wrong password, so the answer
// doesn't say which one was right.
var ErrInvalidCredentials = errors.New("invalid email or password")

// TooManyAttemptsError is Login's error once the attempt limit is reached.
type TooManyAttemptsError struct {
	RetryAfter time.Duration
}

func (e *TooManyAttemptsError) Error() string { return "too many failed logins, try again later" }

// Limiter counts login attempts (RedisLimiter).
type Limiter interface {
	// Attempt counts one more attempt. blocked > 0: over the limit, for that much longer.
	Attempt(ctx context.Context) (blocked time.Duration, err error)
	Reset(ctx context.Context) error
}

type Auth struct {
	email        string
	passwordHash []byte
	secret       []byte
	limiter      Limiter
}

func New(cfg *config.Auth, limiter Limiter) *Auth {
	return &Auth{
		email:        normalizeEmail(cfg.Email),
		passwordHash: []byte(cfg.PasswordHash),
		secret:       []byte(cfg.JWTSecret),
		limiter:      limiter,
	}
}

// Login checks the credentials and returns a signed JWT.
func (a *Auth) Login(ctx context.Context, email, password string) (string, error) {
	// Count before checking the password. Counting only failures, after the check, would let
	// many guesses sent at the same moment all pass before the first one is counted.
	blocked, err := a.limiter.Attempt(ctx)
	if err != nil {
		return "", fmt.Errorf("count login attempt: %w", err)
	}
	if blocked > 0 {
		return "", &TooManyAttemptsError{RetryAfter: blocked}
	}

	// always run bcrypt, so a wrong email takes as long as a wrong password
	emailOK := subtle.ConstantTimeCompare([]byte(normalizeEmail(email)), []byte(a.email)) == 1
	passwordOK := bcrypt.CompareHashAndPassword(a.passwordHash, []byte(password)) == nil
	if !emailOK || !passwordOK {
		return "", ErrInvalidCredentials
	}
	if err := a.limiter.Reset(ctx); err != nil {
		return "", fmt.Errorf("reset login attempts: %w", err)
	}
	return a.issueToken(time.Now())
}

func (a *Auth) issueToken(now time.Time) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   a.email,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(TokenTTL)),
	}).SignedString(a.secret)
}

// verify returns the email a token was issued to.
func (a *Auth) verify(token string) (string, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return a.secret, nil },
		// only accept HS256, so a token can't pick another alg (e.g. "none")
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		// a token from before AUTH_EMAIL changed is no longer valid
		jwt.WithSubject(a.email),
	)
	return claims.Subject, err
}

// HashPassword makes the value for AUTH_PASSWORD_HASH.
func HashPassword(password string) (string, error) {
	// bcrypt can't use more than 72 bytes
	if len(password) < 8 || len(password) > 72 {
		return "", errors.New("password must be 8 to 72 bytes long")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), hashCost)
	return string(hash), err
}

func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
