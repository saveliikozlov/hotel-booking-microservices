package postgres

import (
	"context"
	"errors"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/app"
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

func (r *Repository) ListHotels(ctx context.Context, page pagination.Page, includeRooms bool) ([]app.Hotel, error) {
	rows, err := r.db.Query(ctx, `select id, name, address, city, star_rating, description from hotels order by name limit $1 offset $2`, page.Limit, page.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hotels []app.Hotel
	for rows.Next() {
		var h app.Hotel
		if err := rows.Scan(&h.ID, &h.Name, &h.Address, &h.City, &h.StarRating, &h.Description); err != nil {
			return nil, err
		}
		hotels = append(hotels, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !includeRooms {
		return hotels, nil
	}
	for i := range hotels {
		rooms, err := r.ListRoomsByHotel(ctx, hotels[i].ID)
		if err != nil {
			return nil, err
		}
		hotels[i].Rooms = rooms
	}
	return hotels, nil
}

func (r *Repository) GetHotel(ctx context.Context, id uuid.UUID, includeRooms bool) (app.Hotel, error) {
	var h app.Hotel
	err := r.db.QueryRow(ctx, `select id, name, address, city, star_rating, description from hotels where id=$1`, id).
		Scan(&h.ID, &h.Name, &h.Address, &h.City, &h.StarRating, &h.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.Hotel{}, app.ErrNotFound
	}
	if err != nil {
		return app.Hotel{}, err
	}
	if !includeRooms {
		return h, nil
	}
	rooms, err := r.ListRoomsByHotel(ctx, id)
	if err != nil {
		return app.Hotel{}, err
	}
	h.Rooms = rooms
	return h, nil
}

func (r *Repository) CreateHotel(ctx context.Context, hotel app.Hotel) (app.Hotel, error) {
	_, err := r.db.Exec(ctx, `insert into hotels (id, name, address, city, star_rating, description) values ($1,$2,$3,$4,$5,$6)`,
		hotel.ID, hotel.Name, hotel.Address, hotel.City, hotel.StarRating, hotel.Description)
	if err != nil {
		return app.Hotel{}, err
	}
	return r.GetHotel(ctx, hotel.ID, true)
}

func (r *Repository) UpdateHotel(ctx context.Context, hotel app.Hotel) (app.Hotel, error) {
	tag, err := r.db.Exec(ctx, `update hotels set name=$2, address=$3, city=$4, star_rating=$5, description=$6 where id=$1`,
		hotel.ID, hotel.Name, hotel.Address, hotel.City, hotel.StarRating, hotel.Description)
	if err != nil {
		return app.Hotel{}, err
	}
	if tag.RowsAffected() == 0 {
		return app.Hotel{}, app.ErrNotFound
	}
	return r.GetHotel(ctx, hotel.ID, true)
}

func (r *Repository) DeleteHotel(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `delete from hotels where id=$1`, id)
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

func (r *Repository) ListRooms(ctx context.Context, hotelID *uuid.UUID, page pagination.Page) ([]app.Room, error) {
	if hotelID != nil {
		rows, err := r.db.Query(ctx, `select id, hotel_id, room_number, type, price_per_night_cents, max_guests from rooms where hotel_id=$1 order by room_number limit $2 offset $3`, *hotelID, page.Limit, page.Offset)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanRooms(rows)
	}
	rows, err := r.db.Query(ctx, `select id, hotel_id, room_number, type, price_per_night_cents, max_guests from rooms order by room_number limit $1 offset $2`, page.Limit, page.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRooms(rows)
}

func (r *Repository) ListRoomsByHotel(ctx context.Context, hotelID uuid.UUID) ([]app.Room, error) {
	rows, err := r.db.Query(ctx, `select id, hotel_id, room_number, type, price_per_night_cents, max_guests from rooms where hotel_id=$1 order by room_number`, hotelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRooms(rows)
}

func (r *Repository) GetRoom(ctx context.Context, id uuid.UUID) (app.Room, error) {
	var room app.Room
	err := r.db.QueryRow(ctx, `select id, hotel_id, room_number, type, price_per_night_cents, max_guests from rooms where id=$1`, id).
		Scan(&room.ID, &room.HotelID, &room.RoomNumber, &room.Type, &room.PricePerNightCents, &room.MaxGuests)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.Room{}, app.ErrNotFound
	}
	return room, err
}

func (r *Repository) CreateRoom(ctx context.Context, room app.Room) (app.Room, error) {
	_, err := r.db.Exec(ctx, `insert into rooms (id, hotel_id, room_number, type, price_per_night_cents, max_guests) values ($1,$2,$3,$4,$5,$6)`,
		room.ID, room.HotelID, room.RoomNumber, room.Type, room.PricePerNightCents, room.MaxGuests)
	if isFKViolation(err) {
		return app.Room{}, app.ErrNotFound
	}
	if isUniqueViolation(err) {
		return app.Room{}, app.ErrDuplicate
	}
	if err != nil {
		return app.Room{}, err
	}
	return r.GetRoom(ctx, room.ID)
}

func (r *Repository) UpdateRoom(ctx context.Context, room app.Room) (app.Room, error) {
	tag, err := r.db.Exec(ctx, `update rooms set room_number=$2, type=$3, price_per_night_cents=$4, max_guests=$5 where id=$1`,
		room.ID, room.RoomNumber, room.Type, room.PricePerNightCents, room.MaxGuests)
	if isUniqueViolation(err) {
		return app.Room{}, app.ErrDuplicate
	}
	if err != nil {
		return app.Room{}, err
	}
	if tag.RowsAffected() == 0 {
		return app.Room{}, app.ErrNotFound
	}
	return r.GetRoom(ctx, room.ID)
}

func (r *Repository) DeleteRoom(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `delete from rooms where id=$1`, id)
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

func scanRooms(rows pgx.Rows) ([]app.Room, error) {
	var rooms []app.Room
	for rows.Next() {
		var room app.Room
		if err := rows.Scan(&room.ID, &room.HotelID, &room.RoomNumber, &room.Type, &room.PricePerNightCents, &room.MaxGuests); err != nil {
			return nil, err
		}
		rooms = append(rooms, room)
	}
	return rooms, rows.Err()
}

func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
