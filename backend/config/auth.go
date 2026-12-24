package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const minJWTSecretLen = 32

// Auth is the login config. Only the api binary needs it, so the scheduler and worker
// never hold these secrets.
type Auth struct {
	Email        string
	PasswordHash string // bcrypt
	JWTSecret    string
}

// LoadAuth has no defaults: a missing or weak value stops the API from starting.
// Call it after Load, which reads .env. Errors never print the values.
func LoadAuth() (*Auth, error) {
	a := &Auth{
		Email:        strings.TrimSpace(os.Getenv("AUTH_EMAIL")),
		PasswordHash: strings.TrimSpace(os.Getenv("AUTH_PASSWORD_HASH")),
		JWTSecret:    strings.TrimSpace(os.Getenv("JWT_SECRET")),
	}
	if a.Email == "" {
		return nil, errors.New("AUTH_EMAIL is required")
	}
	if cost, err := bcrypt.Cost([]byte(a.PasswordHash)); err != nil || cost < bcrypt.DefaultCost {
		return nil, fmt.Errorf("AUTH_PASSWORD_HASH must be a bcrypt hash of cost %d or more, in single quotes in .env (make one: go run ./cmd/api hash-password)", bcrypt.DefaultCost)
	}
	// anyone can test guesses against a JWT offline, so a short secret can be found
	if len(a.JWTSecret) < minJWTSecretLen {
		return nil, fmt.Errorf("JWT_SECRET must be at least %d characters (make one: openssl rand -hex 32)", minJWTSecretLen)
	}
	return a, nil
}
