package config

import (
	"strings"
	"testing"
)

func TestLoadAuth(t *testing.T) {
	const (
		email  = "me@example.com"
		hash   = "$2a$12$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234" // the shape is enough
		secret = "0123456789abcdef0123456789abcdef"
	)
	for _, tc := range []struct {
		name, email, hash, secret string
		wantErr                   string // "" = loads
	}{
		{"all set", email, hash, secret, ""},
		{"no email", "", hash, secret, "AUTH_EMAIL"},
		{"no hash", email, "", secret, "AUTH_PASSWORD_HASH"},
		{"plain password", email, "my-password", secret, "AUTH_PASSWORD_HASH"},
		{"cheap hash", email, strings.Replace(hash, "$12$", "$04$", 1), secret, "AUTH_PASSWORD_HASH"},
		{"no secret", email, hash, "", "JWT_SECRET"},
		{"short secret", email, hash, secret[:31], "JWT_SECRET"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("AUTH_EMAIL", tc.email)
			t.Setenv("AUTH_PASSWORD_HASH", tc.hash)
			t.Setenv("JWT_SECRET", tc.secret)
			_, err := LoadAuth()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("LoadAuth() error = %v", err)
				}
				return
			}
			if err == nil || !strings.HasPrefix(err.Error(), tc.wantErr) {
				t.Fatalf("LoadAuth() error = %v, want one about %s", err, tc.wantErr)
			}
		})
	}
}
