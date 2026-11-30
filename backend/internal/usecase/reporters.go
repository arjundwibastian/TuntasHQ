package usecase

import (
	"context"
	"fmt"

	"tuntashq/internal/domain"
)

type ReporterChange struct {
	Department, Phone, Username, Password, Hash *string
	Active                                      *bool
}
type ReporterInput struct {
	Actor  domain.Actor
	ID     string
	Change ReporterChange
}
type ReporterList struct {
	Items   []domain.Reporter
	HasMore bool
}
type ReporterRepository interface {
	InsertReporter(context.Context, ReporterChange) (domain.Reporter, error)
	UpdateReporter(context.Context, string, ReporterChange) (domain.Reporter, error)
	DeleteReporter(context.Context, string) error
	ReadReporter(context.Context, string) (domain.Reporter, error)
	ListReporters(context.Context, Page) ([]domain.Reporter, error)
}
type Reporters struct{ repo ReporterRepository }

func NewReporters(repo ReporterRepository) *Reporters { return &Reporters{repo: repo} }
func (s *Reporters) Create(ctx context.Context, in ReporterInput) (domain.Reporter, error) {
	if err := requireRole(in.Actor, domain.AdminRole); err != nil {
		return domain.Reporter{}, err
	}
	c := in.Change
	if c.Department == nil || c.Phone == nil || c.Username == nil || c.Password == nil {
		return domain.Reporter{}, fmt.Errorf("%w: department, phone, username and password are required", domain.Invalid)
	}
	if c.Active == nil {
		v := true
		c.Active = &v
	}
	c, err := validateReporter(c)
	if err != nil {
		return domain.Reporter{}, err
	}
	return s.repo.InsertReporter(ctx, c)
}
func (s *Reporters) Update(ctx context.Context, in ReporterInput) (domain.Reporter, error) {
	if err := requireResource(in.Actor, domain.AdminRole, in.ID); err != nil {
		return domain.Reporter{}, err
	}
	c := in.Change
	if c.Department == nil && c.Phone == nil && c.Username == nil && c.Password == nil && c.Active == nil {
		return domain.Reporter{}, fmt.Errorf("%w: provide at least one change", domain.Invalid)
	}
	c, err := validateReporter(c)
	if err != nil {
		return domain.Reporter{}, err
	}
	return s.repo.UpdateReporter(ctx, in.ID, c)
}
func validateReporter(c ReporterChange) (ReporterChange, error) {
	if c.Department != nil {
		name, ok := clean(*c.Department, 200)
		if !ok {
			return c, fmt.Errorf("%w: invalid department name", domain.Invalid)
		}
		c.Department = &name
	}
	if c.Phone != nil {
		phone, err := NormalizePhone(*c.Phone)
		if err != nil {
			return c, err
		}
		c.Phone = &phone
	}
	if c.Username != nil {
		username := Username(*c.Username)
		if !usernamePattern.MatchString(username) {
			return c, fmt.Errorf("%w: invalid reporter username", domain.Invalid)
		}
		c.Username = &username
	}
	if c.Password != nil {
		if !ValidPassword(*c.Password) {
			return c, fmt.Errorf("%w: password must contain 12 to 1024 UTF-16 code units", domain.Invalid)
		}
		hash, err := HashPassword(*c.Password)
		if err != nil {
			return c, err
		}
		c.Hash = &hash
		c.Password = nil
	}
	return c, nil
}
func (s *Reporters) Read(ctx context.Context, actor domain.Actor, id string) (domain.Reporter, error) {
	if err := requireResource(actor, domain.AdminRole, id); err != nil {
		return domain.Reporter{}, err
	}
	return s.repo.ReadReporter(ctx, id)
}
func (s *Reporters) Delete(ctx context.Context, actor domain.Actor, id string) error {
	if err := requireResource(actor, domain.AdminRole, id); err != nil {
		return err
	}
	return s.repo.DeleteReporter(ctx, id)
}
func (s *Reporters) List(ctx context.Context, actor domain.Actor, p Page) (ReporterList, error) {
	if err := requireRole(actor, domain.AdminRole); err != nil {
		return ReporterList{}, err
	}
	if !p.Valid() {
		return ReporterList{}, domain.Invalid
	}
	items, err := s.repo.ListReporters(ctx, p)
	more := len(items) > p.Limit
	if more {
		items = items[:p.Limit]
	}
	return ReporterList{Items: items, HasMore: more}, err
}
