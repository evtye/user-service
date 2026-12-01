package service

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrForbidden     = errors.New("An active administrator is required")
	ErrEmailConflict = errors.New("Email is already in use")
)

type FieldError struct {
	Field   string
	Message string
}

func (e *FieldError) Error() string { return e.Field + ": " + e.Message }

type CreateUserInput struct {
	FirstName string
	LastName  string
	Email     string
	Role      string
	IsActive  *bool
}

func validName(s string) bool {
	return s != "" && utf8.RuneCountInString(s) <= 80 && !strings.ContainsRune(s, 0)
}

func validEmail(s string) bool {
	if utf8.RuneCountInString(s) > 254 || strings.Count(s, "@") != 1 || strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		return false
	}
	address, err := mail.ParseAddress(s)
	return err == nil && address.Name == "" && address.Address == s
}

func (s *Users) CreateUser(ctx context.Context, actorID int32, input CreateUserInput) (User, error) {
	fields := UpdateUserInput{FirstName: &input.FirstName, LastName: &input.LastName, Email: &input.Email, Role: &input.Role}
	if err := fields.normalize(); err != nil {
		return User{}, err
	}
	input.FirstName, input.LastName, input.Email = *fields.FirstName, *fields.LastName, *fields.Email
	return s.store.CreateUser(ctx, actorID, input)
}
