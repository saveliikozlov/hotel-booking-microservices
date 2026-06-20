package postgres

import (
	"context"
	"errors"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ReplicaRoomReader struct {
	db *pgxpool.Pool
}

func NewReplicaRoomReader(db *pgxpool.Pool) *ReplicaRoomReader {
	return &ReplicaRoomReader{db: db}
}

func (r *ReplicaRoomReader) GetRoom(ctx context.Context, id uuid.UUID) (app.RoomDetails, error) {
	var room app.RoomDetails
	err := r.db.QueryRow(ctx, `
		select id, hotel_id, room_number, type, price_per_night_cents, max_guests
		from room_replica
		where id = $1 and is_deleted = false`, id).
		Scan(&room.ID, &room.HotelID, &room.RoomNumber, &room.Type, &room.PricePerNightCents, &room.MaxGuests)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.RoomDetails{}, app.ErrNotFound
	}
	if err != nil {
		return app.RoomDetails{}, err
	}
	return room, nil
}
