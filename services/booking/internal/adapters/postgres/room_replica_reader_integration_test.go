//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/google/uuid"
)

func TestReplicaRoomReaderReadsLivePoolAndHidesDeleted(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)
	reader := postgres.NewReplicaRoomReader(pool)

	id := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	hotelID := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1")

	if _, err := reader.GetRoom(ctx, id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("missing room err = %v, want ErrNotFound", err)
	}

	if _, err := repo.UpsertRoomReplica(ctx, app.RoomReplica{ID: id, HotelID: hotelID, RoomNumber: "101", Type: "Double", PricePerNightCents: 10000, MaxGuests: 2, ReplicaLSN: 10}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	room, err := reader.GetRoom(ctx, id)
	if err != nil {
		t.Fatalf("GetRoom: %v", err)
	}
	if room.MaxGuests != 2 || room.PricePerNightCents != 10000 || room.HotelID != hotelID {
		t.Fatalf("room = %+v, want price 10000 max 2 hotel %s", room, hotelID)
	}

	if _, err := repo.UpsertRoomReplica(ctx, app.RoomReplica{ID: id, ReplicaLSN: 20, IsDeleted: true}); err != nil {
		t.Fatalf("delete upsert: %v", err)
	}
	if _, err := reader.GetRoom(ctx, id); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("soft-deleted room err = %v, want ErrNotFound", err)
	}
}
