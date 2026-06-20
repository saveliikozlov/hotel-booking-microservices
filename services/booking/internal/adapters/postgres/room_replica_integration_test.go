//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func readRoomReplica(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) (app.RoomReplica, bool) {
	t.Helper()
	var room app.RoomReplica
	err := pool.QueryRow(ctx, `
		select id, hotel_id, room_number, type, price_per_night_cents, max_guests, replica_lsn, is_deleted
		from room_replica where id = $1`, id).
		Scan(&room.ID, &room.HotelID, &room.RoomNumber, &room.Type, &room.PricePerNightCents, &room.MaxGuests, &room.ReplicaLSN, &room.IsDeleted)
	if err != nil {
		return app.RoomReplica{}, false
	}
	return room, true
}

func TestUpsertRoomReplicaIsLSNGuardedAndIdempotent(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	id := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	hotelID := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1")

	insert := app.RoomReplica{ID: id, HotelID: hotelID, RoomNumber: "101", Type: "Double", PricePerNightCents: 10000, MaxGuests: 2, ReplicaLSN: 10}
	if applied, err := repo.UpsertRoomReplica(ctx, insert); err != nil || !applied {
		t.Fatalf("insert upsert: %v", err)
	}
	got, ok := readRoomReplica(t, ctx, pool, id)
	if !ok || got.ReplicaLSN != 10 || got.PricePerNightCents != 10000 {
		t.Fatalf("after insert = %+v ok=%v, want lsn 10 price 10000", got, ok)
	}

	stale := insert
	stale.ReplicaLSN = 5
	stale.PricePerNightCents = 99999
	if applied, err := repo.UpsertRoomReplica(ctx, stale); err != nil || applied {
		t.Fatalf("stale upsert: %v", err)
	}
	got, _ = readRoomReplica(t, ctx, pool, id)
	if got.ReplicaLSN != 10 || got.PricePerNightCents != 10000 {
		t.Fatalf("stale (lower lsn) overwrote newer data: %+v", got)
	}

	update := insert
	update.ReplicaLSN = 20
	update.PricePerNightCents = 12000
	update.MaxGuests = 3
	if applied, err := repo.UpsertRoomReplica(ctx, update); err != nil || !applied {
		t.Fatalf("update upsert: %v", err)
	}
	got, _ = readRoomReplica(t, ctx, pool, id)
	if got.ReplicaLSN != 20 || got.PricePerNightCents != 12000 || got.MaxGuests != 3 {
		t.Fatalf("update with higher lsn not applied: %+v", got)
	}

	del := app.RoomReplica{ID: id, ReplicaLSN: 25, IsDeleted: true}
	if applied, err := repo.UpsertRoomReplica(ctx, del); err != nil || !applied {
		t.Fatalf("delete upsert: %v", err)
	}
	got, _ = readRoomReplica(t, ctx, pool, id)
	if !got.IsDeleted || got.ReplicaLSN != 25 {
		t.Fatalf("delete not applied: %+v", got)
	}

	redelivered := update
	if applied, err := repo.UpsertRoomReplica(ctx, redelivered); err != nil || applied {
		t.Fatalf("redelivered upsert: %v", err)
	}
	got, _ = readRoomReplica(t, ctx, pool, id)
	if !got.IsDeleted || got.ReplicaLSN != 25 {
		t.Fatalf("redelivered older event resurrected the row: %+v", got)
	}
}
