package portal

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tuntashq/internal/auth"
	"tuntashq/internal/database"
	"tuntashq/internal/fault"
)

type Service struct {
	pool      *pgxpool.Pool
	dummyHash string
}

func New(pool *pgxpool.Pool) (*Service, error) {
	hash, err := auth.HashPassword("unavailable-reporter-" + database.UUID())
	if err != nil {
		return nil, err
	}
	return &Service{pool, hash}, nil
}
func invalidLogin() error {
	return fault.New(401, "INVALID_CREDENTIALS", "Username atau kata sandi tidak valid.")
}
func (s *Service) Login(ctx context.Context, username, password string) (Account, string, error) {
	var account Account
	var token string
	candidate, err := (repository{s.pool}).credentials(ctx, username)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return account, token, err
	}
	hash := s.dummyHash
	if candidate.PasswordHash != nil {
		hash = *candidate.PasswordHash
	}
	valid, err := auth.VerifyPassword(password, hash)
	if err != nil {
		return account, token, err
	}
	if candidate.ID == "" || !valid || !candidate.Active {
		return account, token, invalidLogin()
	}
	err = database.Transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		repo := repository{tx}
		current, err := repo.lockedCredentials(ctx, candidate.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidLogin()
		}
		if err != nil {
			return err
		}
		if !current.Active || current.PasswordHash == nil || *current.PasswordHash != hash || current.Username == nil || *current.Username != username {
			return invalidLogin()
		}
		token, err = auth.NewToken()
		if err != nil {
			return err
		}
		if err = repo.createSession(ctx, current.ID, auth.TokenDigest(token)); err != nil {
			return err
		}
		account = Account{current.ID, *current.Username, current.DepartmentName}
		return nil
	})
	return account, token, err
}
func (s *Service) Authenticate(ctx context.Context, token string) (Account, error) {
	if !auth.ValidToken(token) {
		return Account{}, fault.New(401, "SESSION_EXPIRED", "Silakan masuk kembali.")
	}
	account, err := (repository{s.pool}).authenticate(ctx, auth.TokenDigest(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return account, fault.New(401, "SESSION_EXPIRED", "Sesi berakhir. Silakan masuk kembali.")
	}
	return account, err
}
func (s *Service) Logout(ctx context.Context, token string) error {
	if !auth.ValidToken(token) {
		return nil
	}
	return (repository{s.pool}).revoke(ctx, auth.TokenDigest(token))
}
func (s *Service) List(ctx context.Context, input Query) (List, error) {
	var result List
	err := database.Transaction(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error { var err error; result, err = (repository{tx}).list(ctx, input); return err })
	return result, err
}
func (s *Service) Ticket(ctx context.Context, id string) (Ticket, error) {
	ticket, err := (repository{s.pool}).ticket(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ticket, fault.New(404, "TICKET_NOT_FOUND", "Tiket tidak ditemukan.")
	}
	return ticket, err
}
