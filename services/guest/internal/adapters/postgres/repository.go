package postgres

import (
	"context"
	"errors"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) List(ctx context.Context, page pagination.Page) ([]app.Guest, error) {
	rows, err := r.db.Query(ctx, `select id, first_name, last_name, email, phone, created_at from guests order by created_at, last_name limit $1 offset $2`, page.Limit, page.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var guests []app.Guest
	for rows.Next() {
		var g app.Guest
		if err := rows.Scan(&g.ID, &g.FirstName, &g.LastName, &g.Email, &g.Phone, &g.CreatedAt); err != nil {
			return nil, err
		}
		guests = append(guests, g)
	}
	return guests, rows.Err()
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (app.Guest, error) {
	var g app.Guest
	err := r.db.QueryRow(ctx, `select id, first_name, last_name, email, phone, created_at from guests where id=$1`, id).
		Scan(&g.ID, &g.FirstName, &g.LastName, &g.Email, &g.Phone, &g.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.Guest{}, app.ErrNotFound
	}
	return g, err
}

func (r *Repository) GetByEmail(ctx context.Context, email string) (app.Guest, error) {
	var g app.Guest
	err := r.db.QueryRow(ctx, `select id, first_name, last_name, email, phone, created_at from guests where email=$1`, email).
		Scan(&g.ID, &g.FirstName, &g.LastName, &g.Email, &g.Phone, &g.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.Guest{}, app.ErrNotFound
	}
	return g, err
}

// ExistingIDs returns the subset of ids that exist in the guests table.
func (r *Repository) ExistingIDs(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.db.Query(ctx, `select id from guests where id = any($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		found = append(found, id)
	}
	return found, rows.Err()
}

func (r *Repository) Create(ctx context.Context, guest app.Guest) (app.Guest, error) {
	_, err := r.db.Exec(ctx, `insert into guests (id, first_name, last_name, email, phone) values ($1,$2,$3,$4,$5)`,
		guest.ID, guest.FirstName, guest.LastName, guest.Email, guest.Phone)
	if isUniqueViolation(err) {
		return app.Guest{}, app.ErrDuplicate
	}
	if err != nil {
		return app.Guest{}, err
	}
	return r.Get(ctx, guest.ID)
}

func (r *Repository) Update(ctx context.Context, guest app.Guest) (app.Guest, error) {
	tag, err := r.db.Exec(ctx, `update guests set first_name=$2, last_name=$3, email=$4, phone=$5 where id=$1`,
		guest.ID, guest.FirstName, guest.LastName, guest.Email, guest.Phone)
	if isUniqueViolation(err) {
		return app.Guest{}, app.ErrDuplicate
	}
	if err != nil {
		return app.Guest{}, err
	}
	if tag.RowsAffected() == 0 {
		return app.Guest{}, app.ErrNotFound
	}
	return r.Get(ctx, guest.ID)
}

func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `delete from guests where id=$1`, id)
	if isFKViolation(err) {
		return app.ErrReferenced
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return app.ErrNotFound
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
