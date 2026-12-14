package account

import (
	"context"
	"github.com/golang-jwt/jwt/v5"
	"testing"
	"time"
)

type memory struct{ email, hash string }

func (m *memory) Create(_ context.Context, email, hash string) (int64, error) {
	if m.email == email {
		return 0, ErrExists
	}
	m.email, m.hash = email, hash
	return 42, nil
}
func (m *memory) Lookup(_ context.Context, email string) (int64, string, error) {
	if email != m.email {
		return 0, "", ErrCredentials
	}
	return 42, m.hash, nil
}
func TestAuthentication(t *testing.T) {
	m := new(memory)
	key := make([]byte, 32)
	s := New(m, key, time.Hour)
	const email = "a@example.org"
	const pass = "test-password"
	for _, tc := range []struct {
		name, email, pass string
		register          bool
		want              error
	}{
		{"bad email", "?", pass, true, ErrInvalid}, {"short", email, "short", true, ErrInvalid}, {"register", " A@example.org ", pass, true, nil}, {"duplicate", email, pass, true, ErrExists}, {"wrong", email, "wrongpass", false, ErrCredentials}, {"missing", "b@example.org", pass, false, ErrCredentials}, {"login", email, pass, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, ttl, err := s.Authenticate(t.Context(), tc.email, tc.pass, tc.register)
			if err != tc.want {
				t.Fatal(err)
			}
			if err != nil {
				if raw != "" {
					t.Fatal("unexpected token")
				}
				return
			}
			claims := new(jwt.RegisteredClaims)
			_, err = jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return key, nil }, jwt.WithAudience("taskgo-gateway"), jwt.WithIssuer("taskgo-auth"), jwt.WithExpirationRequired())
			if err != nil || claims.Subject != "42" || ttl != 3600 || m.hash == pass {
				t.Fatalf("invalid session or hash: %v", err)
			}
		})
	}
}
