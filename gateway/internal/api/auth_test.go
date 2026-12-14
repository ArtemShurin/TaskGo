package api

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/metadata"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

func userContext(t *testing.T) context.Context {
	return metadata.AppendToOutgoingContext(t.Context(), "x-user-id", "1")
}

func testToken(t *testing.T) string {
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: "1", Issuer: "taskgo-auth", Audience: jwt.ClaimStrings{"taskgo-gateway"}, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}).SignedString(testKey)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestUnauthorized(t *testing.T) {
	for _, value := range []string{"", "Bearer broken", "Bearer " + testToken(t) + "changed"} {
		req := httptest.NewRequest("GET", "/api/transactions", nil)
		req.Header.Set("Authorization", value)
		rec := httptest.NewRecorder()
		NewRouter(nil, nil, testKey, DefaultTimeout).ServeHTTP(rec, req)
		assertStatus(t, rec, 401)
		assertErrorBody(t, rec, "invalid or expired token")
	}
}
