package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tuntashq/internal/database"
	"tuntashq/internal/fault"
	"tuntashq/internal/validate"
)

type Service struct {
	repo      repository
	dummyHash string
}

func New(db database.Queryer) (*Service, error) {
	hash, err := HashPassword("unavailable-admin-" + database.UUID())
	if err != nil {
		return nil, err
	}
	return &Service{repository{db}, hash}, nil
}

type Login struct {
	Token     string             `json:"token"`
	ExpiresAt database.Timestamp `json:"expiresAt"`
}

func (s *Service) Login(ctx context.Context, username, password string) (Login, error) {
	candidate, err := s.repo.credentials(ctx, username)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Login{}, err
	}
	hash := candidate.PasswordHash
	if hash == "" {
		hash = s.dummyHash
	}
	valid, err := VerifyPassword(password, hash)
	if err != nil {
		return Login{}, err
	}
	if candidate.ID == "" || !valid {
		return Login{}, fault.New(401, "INVALID_CREDENTIALS", "Invalid username or password")
	}
	token, err := NewToken()
	if err != nil {
		return Login{}, err
	}
	expiry, err := s.repo.session(ctx, candidate.ID, TokenDigest(token))
	return Login{token, expiry}, err
}
func (s *Service) Authenticate(ctx context.Context, authorization string) (string, error) {
	const prefix = "Bearer "
	if !strings.HasPrefix(authorization, prefix) || !ValidToken(strings.TrimPrefix(authorization, prefix)) {
		return "", fault.New(401, "UNAUTHORIZED", "Valid bearer token required")
	}
	id, err := s.repo.authenticate(ctx, TokenDigest(strings.TrimPrefix(authorization, prefix)))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fault.New(401, "UNAUTHORIZED", "Token invalid or expired")
	}
	return id, err
}
func Setup(ctx context.Context, db database.Queryer, username, password string) (string, error) {
	username = validate.Trim(username)
	if username == "" || validate.Length(username) > 100 || validate.Length(password) < 12 || validate.Length(password) > 1024 {
		return "", fault.Invalid()
	}
	hash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	id, err := (repository{db}).setup(ctx, username, hash)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return "", fault.New(409, "ADMIN_EXISTS", "An admin already exists; setup never resets it")
	}
	return id, err
}
