package postgres

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"training/user-service/internal/service"
)

type Users struct{ pool *pgxpool.Pool }

func NewUsers(pool *pgxpool.Pool) *Users { return &Users{pool: pool} }

const userColumns = "id, first_name, last_name, email, role, is_active, created_at, updated_at"

func scanUser(row pgx.Row) (service.User, error) {
	var user service.User
	err := row.Scan(&user.ID, &user.FirstName, &user.LastName, &user.Email, &user.Role, &user.IsActive, &user.CreatedAt, &user.UpdatedAt)
	user.CreatedAt = user.CreatedAt.UTC()
	user.UpdatedAt = user.UpdatedAt.UTC()
	return user, err
}

func (s *Users) FindUser(ctx context.Context, id int32) (service.User, error) {
	user, err := scanUser(s.pool.QueryRow(ctx, "SELECT "+userColumns+" FROM users WHERE id=$1 AND deleted_at IS NULL", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return service.User{}, service.ErrUserNotFound
	}
	if err != nil {
		if ctx.Err() != nil {
			return service.User{}, ctx.Err()
		}
		var connectErr *pgconn.ConnectError
		var netErr *net.OpError
		var pgErr *pgconn.PgError
		if errors.As(err, &connectErr) || errors.As(err, &netErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
			(errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "08") || pgErr.Code == "57P01" || pgErr.Code == "57P02" || pgErr.Code == "57P03")) {
			return service.User{}, errors.Join(service.ErrDatabaseUnavailable, err)
		}
	}
	return user, err
}

const filteredUsers = ` FROM users
 WHERE deleted_at IS NULL
   AND ($1::text = '' OR role = $1)
   AND ($2::boolean IS NULL OR is_active = $2)
   AND ($3::text = '' OR strpos(lower(first_name), lower($3)) > 0
                      OR strpos(lower(last_name), lower($3)) > 0
                      OR strpos(lower(email), lower($3)) > 0)`

func (s *Users) ListUsers(ctx context.Context, o service.ListOptions) (service.UserPage, error) {
	// Both queries must see the same snapshot, including when the requested page is empty.
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return service.UserPage{}, err
	}
	defer tx.Rollback(ctx)
	page := service.UserPage{Limit: o.Limit, Offset: o.Offset}
	active := optionalArg(o.Active)
	if err = tx.QueryRow(ctx, "SELECT count(*)"+filteredUsers, o.Role, active, o.Search).Scan(&page.Total); err != nil {
		return service.UserPage{}, err
	}
	direction := " ASC"
	if o.Descending {
		direction = " DESC"
	}
	order := pgx.Identifier{o.Sort}.Sanitize() + direction
	if o.Sort != "id" {
		order += ", id" + direction
	}
	rows, err := tx.Query(ctx, "SELECT "+userColumns+filteredUsers+" ORDER BY "+order+" LIMIT $4 OFFSET $5", o.Role, active, o.Search, o.Limit, o.Offset)
	if err != nil {
		return service.UserPage{}, err
	}
	page.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (service.User, error) { return scanUser(row) })
	if err != nil {
		return service.UserPage{}, err
	}
	if page.Items == nil {
		page.Items = []service.User{}
	}
	return page, tx.Commit(ctx)
}
