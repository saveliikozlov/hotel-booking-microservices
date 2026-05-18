package guest

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrReferenced = errors.New("record is referenced")
	ErrDuplicate  = errors.New("duplicate record")
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) List(ctx context.Context) ([]Guest, error) {
	rows, err := r.db.Query(ctx, `select id, first_name, last_name, email, phone, created_at from guests order by created_at, last_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	guests := []Guest{}
	for rows.Next() {
		var g Guest
		if err := rows.Scan(&g.ID, &g.FirstName, &g.LastName, &g.Email, &g.Phone, &g.CreatedAt); err != nil {
			return nil, err
		}
		guests = append(guests, g)
	}
	return guests, rows.Err()
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Guest, error) {
	var g Guest
	err := r.db.QueryRow(ctx, `select id, first_name, last_name, email, phone, created_at from guests where id=$1`, id).
		Scan(&g.ID, &g.FirstName, &g.LastName, &g.Email, &g.Phone, &g.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Guest{}, ErrNotFound
	}
	return g, err
}

func (r *Repository) GetByEmail(ctx context.Context, email string) (Guest, error) {
	var g Guest
	err := r.db.QueryRow(ctx, `select id, first_name, last_name, email, phone, created_at from guests where email=$1`, email).
		Scan(&g.ID, &g.FirstName, &g.LastName, &g.Email, &g.Phone, &g.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Guest{}, ErrNotFound
	}
	return g, err
}

func (r *Repository) Create(ctx context.Context, in GuestInput) (Guest, error) {
	id := uuid.New()
	_, err := r.db.Exec(ctx, `insert into guests (id, first_name, last_name, email, phone) values ($1,$2,$3,$4,$5)`,
		id, in.FirstName, in.LastName, in.Email, in.Phone)
	if isUniqueViolation(err) {
		return Guest{}, ErrDuplicate
	}
	if err != nil {
		return Guest{}, err
	}
	return r.Get(ctx, id)
}

func (r *Repository) Update(ctx context.Context, id uuid.UUID, in GuestInput) (Guest, error) {
	tag, err := r.db.Exec(ctx, `update guests set first_name=$2, last_name=$3, email=$4, phone=$5 where id=$1`,
		id, in.FirstName, in.LastName, in.Email, in.Phone)
	if isUniqueViolation(err) {
		return Guest{}, ErrDuplicate
	}
	if err != nil {
		return Guest{}, err
	}
	if tag.RowsAffected() == 0 {
		return Guest{}, ErrNotFound
	}
	return r.Get(ctx, id)
}

func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `delete from guests where id=$1`, id)
	if isFKViolation(err) {
		return ErrReferenced
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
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
