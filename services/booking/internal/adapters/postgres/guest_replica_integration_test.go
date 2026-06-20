//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/google/uuid"
)

func TestUpsertGuestReplicaIsLSNGuarded(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)
	id := uuid.MustParse("cccccccc-cccc-cccc-cccc-ccccccccccc1")
	createdAt := time.Date(2026, 6, 20, 12, 30, 45, 0, time.UTC)

	guest := app.GuestReplica{ID: id, FirstName: "Ada", LastName: "Lovelace", Email: "ada@example.com", Phone: "1", CreatedAt: createdAt, ReplicaLSN: 10}
	if applied, err := repo.UpsertGuestReplica(ctx, guest); err != nil || !applied {
		t.Fatalf("insert applied=%v err=%v", applied, err)
	}

	stale := guest
	stale.Email = "stale@example.com"
	stale.ReplicaLSN = 5
	if applied, err := repo.UpsertGuestReplica(ctx, stale); err != nil || applied {
		t.Fatalf("stale applied=%v err=%v", applied, err)
	}

	deleted := app.GuestReplica{ID: id, ReplicaLSN: 20, IsDeleted: true}
	if applied, err := repo.UpsertGuestReplica(ctx, deleted); err != nil || !applied {
		t.Fatalf("delete applied=%v err=%v", applied, err)
	}

	var email string
	var lsn int64
	var isDeleted bool
	if err := pool.QueryRow(ctx, `select email, replica_lsn, is_deleted from guest_replica where id=$1`, id).Scan(&email, &lsn, &isDeleted); err != nil {
		t.Fatalf("read guest replica: %v", err)
	}
	if email != "" || lsn != 20 || !isDeleted {
		t.Fatalf("stored email=%q lsn=%d deleted=%v", email, lsn, isDeleted)
	}

	if applied, err := repo.UpsertGuestReplica(ctx, guest); err != nil || applied {
		t.Fatalf("redelivery applied=%v err=%v", applied, err)
	}
}
