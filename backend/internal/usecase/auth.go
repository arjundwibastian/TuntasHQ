package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/scrypt"
	"tuntashq/internal/domain"
)

const SessionLifetime = time.Hour

type Credential struct {
	Actor domain.Actor
	Hash  string
}
type AuthRepository interface {
	FindCredential(context.Context, bool, string) (Credential, error)
	CreateSession(context.Context, bool, Credential, string) (time.Time, error)
	FindActor(context.Context, bool, string) (domain.Actor, error)
	DeleteSession(context.Context, bool, string) error
	SetupAdmin(context.Context, string, string) error
}
type LoginInput struct {
	Username, Password string
	Reporter           bool
}
type LoginOutput struct {
	Actor     domain.Actor
	Token     string
	ExpiresAt time.Time
}
type Auth struct {
	repo    AuthRepository
	dummy   string
	hashing chan struct{}
}

func NewAuth(repo AuthRepository) (*Auth, error) {
	hash, err := HashPassword("account-missing-fallback")
	if err != nil {
		return nil, err
	}
	return &Auth{repo: repo, dummy: hash, hashing: make(chan struct{}, 4)}, nil
}
func (a *Auth) Login(ctx context.Context, in LoginInput) (LoginOutput, error) {
	username := strings.TrimSpace(in.Username)
	if in.Reporter {
		username = Username(username)
	}
	if username == "" || len(username) > 100 || len(in.Password) > 4096 || strings.ContainsRune(username, 0) || strings.ContainsRune(in.Password, 0) {
		return LoginOutput{}, domain.Unauthorized
	}
	credential, err := a.repo.FindCredential(ctx, in.Reporter, username)
	if err != nil && !errors.Is(err, domain.Missing) {
		return LoginOutput{}, err
	}
	hash := credential.Hash
	if hash == "" {
		hash = a.dummy
	}
	select {
	case a.hashing <- struct{}{}:
	case <-ctx.Done():
		return LoginOutput{}, ctx.Err()
	default:
		return LoginOutput{}, domain.Unavailable
	}
	valid := VerifyPassword(in.Password, hash)
	<-a.hashing
	if !valid || credential.Hash == "" {
		return LoginOutput{}, domain.Unauthorized
	}
	token := base64.RawURLEncoding.EncodeToString(randomBytes(32))
	expires, err := a.repo.CreateSession(ctx, in.Reporter, credential, TokenDigest(token))
	if err != nil {
		return LoginOutput{}, err
	}
	credential.Actor.Role = role(in.Reporter)
	return LoginOutput{Actor: credential.Actor, Token: token, ExpiresAt: expires}, nil
}
func (a *Auth) Actor(ctx context.Context, reporter bool, token string) (domain.Actor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 || len(token) != 43 {
		return domain.Actor{}, domain.Unauthorized
	}
	actor, err := a.repo.FindActor(ctx, reporter, TokenDigest(token))
	if err == nil {
		actor.Role = role(reporter)
	}
	return actor, err
}
func role(reporter bool) domain.Role {
	if reporter {
		return domain.ReporterRole
	}
	return domain.AdminRole
}
func (a *Auth) Logout(ctx context.Context, token string) error {
	return a.logout(ctx, true, token)
}
func (a *Auth) AdminLogout(ctx context.Context, token string) error {
	return a.logout(ctx, false, token)
}
func (a *Auth) logout(ctx context.Context, reporter bool, token string) error {
	if len(token) != 43 {
		return nil
	}
	return a.repo.DeleteSession(ctx, reporter, TokenDigest(token))
}
func (a *Auth) Setup(ctx context.Context, user, password string) error {
	user = strings.TrimSpace(user)
	if _, ok := clean(user, 100); !ok || !ValidPassword(password) {
		return fmt.Errorf("%w: supply an admin username and password of at least 12 characters", domain.Invalid)
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	return a.repo.SetupAdmin(ctx, user, hash)
}
func TokenDigest(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}
func randomBytes(n int) []byte { b := make([]byte, n); rand.Read(b); return b }
func HashPassword(password string) (string, error) {
	salt := hex.EncodeToString(randomBytes(16))
	key, err := scrypt.Key([]byte(password), []byte(salt), 32768, 8, 1, 64)
	if err != nil {
		return "", err
	}
	return "scrypt$32768$8$1$" + salt + "$" + hex.EncodeToString(key), nil
}
func VerifyPassword(password, hash string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || strings.Join(parts[:4], "$") != "scrypt$32768$8$1" || len(parts[4]) != 32 || len(parts[5]) != 128 {
		return false
	}
	if _, err := hex.DecodeString(parts[4]); err != nil {
		return false
	}
	expected, err := hex.DecodeString(parts[5])
	if err != nil {
		return false
	}
	key, err := scrypt.Key([]byte(password), []byte(parts[4]), 32768, 8, 1, 64)
	return err == nil && subtle.ConstantTimeCompare(key, expected) == 1
}
