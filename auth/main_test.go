package main

import (
	"strings"
	"testing"
)

func TestInvalidConfig(t *testing.T) {
	for _, tc := range []struct{ name, key, ttl, want string }{
		{"no secret", "", "1h", "JWT_SECRET"},
		{"short secret", "bad", "1h", "JWT_SECRET"},
		{"bad duration", strings.Repeat("x", 32), "never", "JWT_TTL"},
		{"short duration", strings.Repeat("x", 32), "500ms", "JWT_TTL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("JWT_SECRET", tc.key)
			t.Setenv("JWT_TTL", tc.ttl)
			if err := run(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v", err)
			}
		})
	}
}
