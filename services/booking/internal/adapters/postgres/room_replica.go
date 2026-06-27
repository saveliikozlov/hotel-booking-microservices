package postgres

import (
	"context"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
)

func (r *Repository) UpsertRoomReplica(ctx context.Context, room app.RoomReplica) (bool, error) {
	result, err := r.db.Exec(ctx, `
		insert into room_replica (id, hotel_id, room_number, type, price_per_night_cents, max_guests, replica_lsn, is_deleted, updated_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, now())
		on conflict (id) do update set
			hotel_id = excluded.hotel_id,
			room_number = excluded.room_number,
			type = excluded.type,
			price_per_night_cents = excluded.price_per_night_cents,
			max_guests = excluded.max_guests,
			replica_lsn = excluded.replica_lsn,
			is_deleted = excluded.is_deleted,
			updated_at = now()
		where excluded.replica_lsn > room_replica.replica_lsn`,
		room.ID, room.HotelID, room.RoomNumber, room.Type, room.PricePerNightCents, room.MaxGuests, room.ReplicaLSN, room.IsDeleted)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() > 0, nil
}
