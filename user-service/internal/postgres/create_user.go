package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"training/user-service/internal/service"
)

// Hold the actor's row through the write so a concurrent revocation and the
// protected operation are ordered consistently. Multiple creators may share the lock.
func requireActiveAdmin(ctx context.Context, tx pgx.Tx, actorID int32) error {
	var id int32
	err := tx.QueryRow(ctx, `SELECT id FROM users
		WHERE id = $1 AND role = 'admin' AND is_active AND deleted_at IS NULL
		FOR SHARE`, actorID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ErrForbidden
	}
	return err
}

func (s *Users) CreateUser(ctx context.Context, actorID int32, input service.CreateUserInput) (service.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return service.User{}, err
	}
	defer tx.Rollback(ctx)
	if err := requireActiveAdmin(ctx, tx, actorID); err != nil {
		return service.User{}, err
	}
	active := input.IsActive == nil || *input.IsActive
	user, err := scanUser(tx.QueryRow(ctx, `INSERT INTO users (first_name,last_name,email,role,is_active)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (email) DO NOTHING RETURNING `+userColumns,
		input.FirstName, input.LastName, input.Email, input.Role, active))
	if errors.Is(err, pgx.ErrNoRows) {
		return service.User{}, service.ErrEmailConflict
	}
	if err != nil {
		return service.User{}, err
	}
	return user, tx.Commit(ctx)
}
