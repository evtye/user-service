package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"training/user-service/internal/service"
)

func (s *Users) editAsAdmin(ctx context.Context, actorID, id int32, edit func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Always lock the two rows in ID order, including self-edits and admins editing each other.
		if _, err := tx.Exec(ctx, "SELECT id FROM users WHERE id IN ($1, $2) ORDER BY id FOR UPDATE", actorID, id); err != nil {
			return err
		}
		if err := requireActiveAdmin(ctx, tx, actorID); err != nil {
			return err
		}
		return edit(tx)
	})
}

// Pass scalar values to pgx so its tracer can log each supplied SQL argument.
func optionalArg[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func (s *Users) UpdateUser(ctx context.Context, actorID, id int32, input service.UpdateUserInput) (service.User, error) {
	var user service.User
	err := s.editAsAdmin(ctx, actorID, id, func(tx pgx.Tx) error {
		var err error
		user, err = scanUser(tx.QueryRow(ctx, `UPDATE users SET
   first_name=COALESCE($2, first_name), last_name=COALESCE($3, last_name),
   email=COALESCE($4, email), role=COALESCE($5, role),
   is_active=COALESCE($6, is_active), updated_at=statement_timestamp()
   WHERE id=$1 AND deleted_at IS NULL RETURNING `+userColumns, id,
			optionalArg(input.FirstName), optionalArg(input.LastName), optionalArg(input.Email), optionalArg(input.Role), optionalArg(input.IsActive)))
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ErrUserNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
			return service.ErrEmailConflict
		}
		return err
	})
	if err != nil {
		return service.User{}, err
	}
	return user, nil
}

func (s *Users) DeleteUser(ctx context.Context, actorID, id int32) error {
	return s.editAsAdmin(ctx, actorID, id, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `UPDATE users SET is_active=false,
   deleted_at=statement_timestamp(), updated_at=statement_timestamp()
   WHERE id=$1 AND deleted_at IS NULL`, id)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return service.ErrUserNotFound
		}
		return nil
	})
}
