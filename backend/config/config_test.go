package config

import "testing"

func TestLoadPort(t *testing.T) {
	for _, tc := range []struct {
		port    string
		wantErr bool
	}{
		{"8080", false},
		{"0", true},
		{"65536", true},
		{"abc", true},
	} {
		t.Run(tc.port, func(t *testing.T) {
			t.Setenv("PORT", tc.port)
			cfg, err := Load()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Load() error = %v, wantErr %v", err, tc.wantErr)
			}
			if err == nil && cfg.Port != tc.port {
				t.Errorf("Port = %q, want %q", cfg.Port, tc.port)
			}
		})
	}
}
