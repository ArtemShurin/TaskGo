package account

import (
	"context"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalid     = errors.New("expected a valid email and a password of 8 to 72 bytes")
	ErrCredentials = errors.New("invalid email or password")
	ErrExists      = errors.New("email already registered")
)

type Repository interface {
	Create(context.Context, string, string) (int64, error)
	Lookup(context.Context, string) (int64, string, error)
}

type Service struct {
	repo Repository
	key  []byte
	ttl  time.Duration
}

func New(repo Repository, key []byte, ttl time.Duration) *Service {
	return &Service{repo: repo, key: key, ttl: ttl}
}

func (s *Service) Authenticate(ctx context.Context, email, password string, register bool) (string, int64, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 || len(password) < 8 || len(password) > 72 || strings.TrimSpace(password) == "" {
		return "", 0, ErrInvalid
	}
	var id int64
	if register {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return "", 0, err
		}
		id, err = s.repo.Create(ctx, email, string(hash))
		if err != nil {
			return "", 0, err
		}
	} else {
		var hash string
		id, hash, err = s.repo.Lookup(ctx, email)
		if err != nil {
			return "", 0, err
		}
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
			return "", 0, ErrCredentials
		}
	}
	now := time.Now()
	claims := jwt.RegisteredClaims{Issuer: "taskgo-auth", Subject: strconv.FormatInt(id, 10), Audience: jwt.ClaimStrings{"taskgo-gateway"}, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl))}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.key)
	return token, int64(s.ttl / time.Second), err
}
