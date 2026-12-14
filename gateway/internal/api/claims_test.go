package api

import (
	"github.com/golang-jwt/jwt/v5"
	"net/http/httptest"
	"testing"
	"time"
)

func TestInvalidClaims(t *testing.T) {
	for _, tc := range []struct {
		name, issuer, subject string
		ttl                   time.Duration
	}{
		{"expired", "taskgo-auth", "1", -time.Hour}, {"other issuer", "other", "1", time.Hour}, {"legacy owner", "taskgo-auth", "0", time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := jwt.RegisteredClaims{Issuer: tc.issuer, Subject: tc.subject, Audience: jwt.ClaimStrings{"taskgo-gateway"}, ExpiresAt: jwt.NewNumericDate(time.Now().Add(tc.ttl))}
			token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(testKey)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", "/api/budgets", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			NewRouter(nil, nil, testKey, DefaultTimeout).ServeHTTP(rec, req)
			assertStatus(t, rec, 401)
		})
	}
}
