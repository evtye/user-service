package service

import (
	"context"
	"strings"
)

type UpdateUserInput struct {
	FirstName *string
	LastName  *string
	Email     *string
	Role      *string
	IsActive  *bool
}

// Normalize supplied fields only. A nil field in a PATCH keeps the stored value.
func (p *UpdateUserInput) normalize() error {
	if p.FirstName != nil {
		name := strings.TrimSpace(*p.FirstName)
		if !validName(name) {
			return &FieldError{"first_name", "Expected a name of 1–80 characters"}
		}
		p.FirstName = &name
	}
	if p.LastName != nil {
		name := strings.TrimSpace(*p.LastName)
		if !validName(name) {
			return &FieldError{"last_name", "Expected a name of 1–80 characters"}
		}
		p.LastName = &name
	}
	if p.Email != nil {
		email := strings.ToLower(strings.TrimSpace(*p.Email))
		if !validEmail(email) {
			return &FieldError{"email", "Expected a single email address of at most 254 characters"}
		}
		p.Email = &email
	}
	if p.Role != nil && *p.Role != "admin" && *p.Role != "employee" {
		return &FieldError{"role", "Expected admin or employee"}
	}
	return nil
}

func (s *Users) UpdateUser(ctx context.Context, actorID, id int32, input UpdateUserInput) (User, error) {
	if input == (UpdateUserInput{}) {
		return User{}, &FieldError{"body", "Provide at least one user field"}
	}
	if err := input.normalize(); err != nil {
		return User{}, err
	}
	return s.store.UpdateUser(ctx, actorID, id, input)
}

func (s *Users) DeleteUser(ctx context.Context, actorID, id int32) error {
	return s.store.DeleteUser(ctx, actorID, id)
}
