package hotel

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

func (r *Repository) ListHotels(ctx context.Context) ([]Hotel, error) {
	rows, err := r.db.Query(ctx, `select id, name, address, city, star_rating, description from hotels order by name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hotels := []Hotel{}
	for rows.Next() {
		var h Hotel
		if err := rows.Scan(&h.ID, &h.Name, &h.Address, &h.City, &h.StarRating, &h.Description); err != nil {
			return nil, err
		}
		hotels = append(hotels, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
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

func (r *Repository) GetHotel(ctx context.Context, id uuid.UUID) (Hotel, error) {
	var h Hotel
	err := r.db.QueryRow(ctx, `select id, name, address, city, star_rating, description from hotels where id=$1`, id).
		Scan(&h.ID, &h.Name, &h.Address, &h.City, &h.StarRating, &h.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return Hotel{}, ErrNotFound
	}
	if err != nil {
		return Hotel{}, err
	}
	rooms, err := r.ListRoomsByHotel(ctx, id)
	if err != nil {
		return Hotel{}, err
	}
	h.Rooms = rooms
	return h, nil
}

func (r *Repository) CreateHotel(ctx context.Context, in HotelInput) (Hotel, error) {
	id := uuid.New()
	_, err := r.db.Exec(ctx, `insert into hotels (id, name, address, city, star_rating, description) values ($1,$2,$3,$4,$5,$6)`,
		id, in.Name, in.Address, in.City, in.StarRating, in.Description)
	if err != nil {
		return Hotel{}, err
	}
	return r.GetHotel(ctx, id)
}

func (r *Repository) UpdateHotel(ctx context.Context, id uuid.UUID, in HotelInput) (Hotel, error) {
	tag, err := r.db.Exec(ctx, `update hotels set name=$2, address=$3, city=$4, star_rating=$5, description=$6 where id=$1`,
		id, in.Name, in.Address, in.City, in.StarRating, in.Description)
	if err != nil {
		return Hotel{}, err
	}
	if tag.RowsAffected() == 0 {
		return Hotel{}, ErrNotFound
	}
	return r.GetHotel(ctx, id)
}

func (r *Repository) DeleteHotel(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `delete from hotels where id=$1`, id)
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

func (r *Repository) ListRooms(ctx context.Context, hotelID *uuid.UUID) ([]Room, error) {
	if hotelID != nil {
		return r.ListRoomsByHotel(ctx, *hotelID)
	}
	rows, err := r.db.Query(ctx, `select id, hotel_id, room_number, type, price_per_night_cents, max_guests from rooms order by room_number`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRooms(rows)
}

func (r *Repository) ListRoomsByHotel(ctx context.Context, hotelID uuid.UUID) ([]Room, error) {
	rows, err := r.db.Query(ctx, `select id, hotel_id, room_number, type, price_per_night_cents, max_guests from rooms where hotel_id=$1 order by room_number`, hotelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRooms(rows)
}

func (r *Repository) GetRoom(ctx context.Context, id uuid.UUID) (Room, error) {
	var room Room
	err := r.db.QueryRow(ctx, `select id, hotel_id, room_number, type, price_per_night_cents, max_guests from rooms where id=$1`, id).
		Scan(&room.ID, &room.HotelID, &room.RoomNumber, &room.Type, &room.PricePerNightCents, &room.MaxGuests)
	if errors.Is(err, pgx.ErrNoRows) {
		return Room{}, ErrNotFound
	}
	return room, err
}

func (r *Repository) CreateRoom(ctx context.Context, in RoomInput) (Room, error) {
	id := uuid.New()
	_, err := r.db.Exec(ctx, `insert into rooms (id, hotel_id, room_number, type, price_per_night_cents, max_guests) values ($1,$2,$3,$4,$5,$6)`,
		id, in.HotelID, in.RoomNumber, in.Type, in.PricePerNightCents, in.MaxGuests)
	if isFKViolation(err) {
		return Room{}, ErrNotFound
	}
	if isUniqueViolation(err) {
		return Room{}, ErrDuplicate
	}
	if err != nil {
		return Room{}, err
	}
	return r.GetRoom(ctx, id)
}

func (r *Repository) UpdateRoom(ctx context.Context, id uuid.UUID, in RoomInput) (Room, error) {
	tag, err := r.db.Exec(ctx, `update rooms set room_number=$2, type=$3, price_per_night_cents=$4, max_guests=$5 where id=$1`,
		id, in.RoomNumber, in.Type, in.PricePerNightCents, in.MaxGuests)
	if isUniqueViolation(err) {
		return Room{}, ErrDuplicate
	}
	if err != nil {
		return Room{}, err
	}
	if tag.RowsAffected() == 0 {
		return Room{}, ErrNotFound
	}
	return r.GetRoom(ctx, id)
}

func (r *Repository) DeleteRoom(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `delete from rooms where id=$1`, id)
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

func scanRooms(rows pgx.Rows) ([]Room, error) {
	rooms := []Room{}
	for rows.Next() {
		var room Room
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
