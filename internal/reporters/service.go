package reporters

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tuntashq/internal/auth"
	"tuntashq/internal/database"
	"tuntashq/internal/fault"
	"tuntashq/internal/validate"
)

type Input struct {
	DepartmentName, Phone, Username, Password string
	Active                                    bool
}
type Change struct {
	DepartmentName, Phone, Username, Password *string
	Active                                    *bool
}
type RevokeDrafts func(context.Context, pgx.Tx, string, string) error
type Service struct {
	pool   *pgxpool.Pool
	revoke RevokeDrafts
}

func New(pool *pgxpool.Pool, revoke RevokeDrafts) *Service { return &Service{pool, revoke} }
func normalizePhone(value string) (string, error) {
	value = strings.Map(func(r rune) rune {
		if validate.Trim(string(r)) == "" || r == '(' || r == ')' || r == '-' {
			return -1
		}
		return r
	}, validate.Trim(value))
	if !regexp.MustCompile(`^\+[1-9]\d{7,14}$`).MatchString(value) {
		return "", fault.Invalid("phone")
	}
	return value, nil
}
func normalize(change Change) (Change, error) {
	if change.DepartmentName != nil {
		value, err := validate.Text(*change.DepartmentName, 200)
		if err != nil {
			return change, fault.Invalid("departmentName")
		}
		change.DepartmentName = &value
	}
	if change.Phone != nil {
		value, err := normalizePhone(*change.Phone)
		if err != nil {
			return change, err
		}
		change.Phone = &value
	}
	if change.Username != nil {
		value, err := validate.Username(*change.Username)
		if err != nil {
			return change, err
		}
		change.Username = &value
	}
	if change.Password != nil {
		if err := validate.Password(*change.Password); err != nil {
			return change, err
		}
	}
	return change, nil
}
func (s *Service) Create(ctx context.Context, input Input) (Reporter, error) {
	change, err := normalize(Change{DepartmentName: &input.DepartmentName, Phone: &input.Phone, Username: &input.Username, Password: &input.Password})
	if err != nil {
		return Reporter{}, err
	}
	input.DepartmentName = *change.DepartmentName
	input.Phone = *change.Phone
	input.Username = *change.Username
	hash, err := auth.HashPassword(input.Password)
	if err != nil {
		return Reporter{}, err
	}
	result, err := (Repository{s.pool}).Create(ctx, input, hash)
	return result, duplicate(err)
}
func (s *Service) List(ctx context.Context, page validate.Page) ([]Reporter, error) {
	return (Repository{s.pool}).List(ctx, page)
}
func (s *Service) Get(ctx context.Context, id string) (Reporter, error) {
	result, err := (Repository{s.pool}).Find(ctx, id, false)
	return result, missing(err)
}
func (s *Service) Update(ctx context.Context, id string, change Change) (Reporter, error) {
	var result Reporter
	if change.DepartmentName == nil && change.Phone == nil && change.Username == nil && change.Password == nil && change.Active == nil {
		return result, fault.Invalid("")
	}
	change, err := normalize(change)
	if err != nil {
		return result, err
	}
	var hash *string
	if change.Password != nil {
		value, e := auth.HashPassword(*change.Password)
		if e != nil {
			return result, e
		}
		hash = &value
	}
	err = database.Transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		repo := Repository{tx}
		current, err := repo.Find(ctx, id, true)
		if err != nil {
			return missing(err)
		}
		if current.Username == nil && (change.Username != nil || hash != nil) && (change.Username == nil || hash == nil) {
			return fault.New(400, "CREDENTIALS_REQUIRED", "Provision username and password together")
		}
		next := current
		if change.DepartmentName != nil {
			next.DepartmentName = *change.DepartmentName
		}
		if change.Phone != nil {
			next.Phone = *change.Phone
		}
		if change.Active != nil {
			next.Active = *change.Active
		}
		if change.Username != nil {
			next.Username = change.Username
		}
		rebind := next.Phone != current.Phone || next.Active != current.Active
		if rebind {
			if err = s.revoke(ctx, tx, id, "authorization_changed"); err != nil {
				return err
			}
		}
		usernameChanged := (next.Username == nil) != (current.Username == nil) || (next.Username != nil && current.Username != nil && *next.Username != *current.Username)
		if hash != nil || !next.Active || usernameChanged {
			if err = repo.RevokeSessions(ctx, id); err != nil {
				return err
			}
		}
		result, err = repo.Update(ctx, next, rebind, hash)
		return err
	})
	return result, duplicate(err)
}
func (s *Service) Delete(ctx context.Context, id string) error {
	return database.Transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		repo := Repository{tx}
		if _, err := repo.Find(ctx, id, true); err != nil {
			return missing(err)
		}
		if err := s.revoke(ctx, tx, id, "reporter_deleted"); err != nil {
			return err
		}
		return repo.Delete(ctx, id)
	})
}
func missing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fault.New(404, "REPORTER_NOT_FOUND", "Reporter not found")
	}
	return err
}
func duplicate(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		if pg.ConstraintName == "reporters_username_key" {
			return fault.New(409, "USERNAME_EXISTS", "Username already registered")
		}
		return fault.New(409, "PHONE_EXISTS", "Phone number already registered")
	}
	return err
}
