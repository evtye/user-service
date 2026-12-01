package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

type User struct {
	ID        int32     `json:"id"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ListOptions struct {
	Role       string
	Active     *bool
	Search     string
	Sort       string
	Descending bool
	Limit      int
	Offset     int64
}

type UserPage struct {
	Items  []User `json:"items"`
	Total  int64  `json:"total"`
	Limit  int    `json:"limit"`
	Offset int64  `json:"offset"`
}

var (
	ErrInvalidInput        = errors.New("invalid input")
	ErrUserNotFound        = errors.New("user not found")
	ErrDatabaseUnavailable = errors.New("database unavailable")
)

type UserStore interface {
	UpdateUser(context.Context, int32, int32, UpdateUserInput) (User, error)
	DeleteUser(context.Context, int32, int32) error
	CreateUser(context.Context, int32, CreateUserInput) (User, error)
	FindUser(context.Context, int32) (User, error)
	ListUsers(context.Context, ListOptions) (UserPage, error)
}

type Users struct{ store UserStore }

func NewUsers(store UserStore) *Users { return &Users{store: store} }

// GetUser is shared by REST and the GetUser RPC.
func (s *Users) GetUser(ctx context.Context, id int32) (User, error) {
	if id <= 0 {
		return User{}, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}
	return s.store.FindUser(ctx, id)
}
func (s *Users) ListUsers(ctx context.Context, o ListOptions) (UserPage, error) {
	if o.Limit < 1 || o.Limit > 100 || o.Offset < 0 {
		return UserPage{}, fmt.Errorf("%w: limit must be 1–100 and offset must be nonnegative", ErrInvalidInput)
	}
	if o.Role != "" && o.Role != "admin" && o.Role != "employee" {
		return UserPage{}, fmt.Errorf("%w: unsupported role", ErrInvalidInput)
	}
	if !slices.Contains([]string{"id", "first_name", "last_name", "email", "created_at"}, o.Sort) {
		return UserPage{}, fmt.Errorf("%w: unsupported sort field", ErrInvalidInput)
	}
	return s.store.ListUsers(ctx, o)
}
