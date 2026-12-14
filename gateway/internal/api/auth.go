package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	auth "gateway/auth/v1"
	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/metadata"
)

func authorize(key []byte, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fields := strings.Fields(r.Header.Get("Authorization"))
		if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") || len(key) < 32 {
			unauthorized(w)
			return
		}
		claims := new(jwt.RegisteredClaims)
		token, err := jwt.ParseWithClaims(fields[1], claims, func(*jwt.Token) (any, error) { return key, nil },
			jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("taskgo-auth"), jwt.WithAudience("taskgo-gateway"), jwt.WithExpirationRequired())
		id, idErr := strconv.ParseInt(claims.Subject, 10, 64)
		if err != nil || !token.Valid || idErr != nil || id <= 0 {
			unauthorized(w)
			return
		}
		ctx := metadata.AppendToOutgoingContext(r.Context(), "x-user-id", strconv.FormatInt(id, 10))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, 401, "invalid or expired token")
}

func credentials(client auth.AuthServiceClient, register bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		if d.Decode(&body) != nil || d.Decode(new(any)) != io.EOF || body.Email == "" || body.Password == "" {
			writeError(w, 400, "email and password required")
			return
		}
		req := &auth.Credentials{Email: body.Email, Password: body.Password}
		var session *auth.Session
		var err error
		code := 200
		if register {
			session, err = client.Register(r.Context(), req)
			code = 201
		} else {
			session, err = client.Login(r.Context(), req)
		}
		if err != nil {
			writeRPCError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, code, map[string]any{"access_token": session.AccessToken, "expires_in": session.ExpiresIn, "token_type": "Bearer"})
	}
}
