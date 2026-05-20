//go:build integration

package db_test

import (
	"context"
	"sync"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/db"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func postgresURL(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("booking"),
		tcpostgres.WithUsername("booking"),
		tcpostgres.WithPassword("booking"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
		),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})
	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	return url
}

// TestMigrate_AppliesSchema verifies that Migrate creates the expected tables.
func TestMigrate_AppliesSchema(t *testing.T) {
	url := postgresURL(t)

	if err := db.Migrate(url); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	tables := []string{"hotels", "rooms", "guests", "bookings", "booking_guests"}
	for _, table := range tables {
		var exists bool
		err := pool.QueryRow(ctx,
			`SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = $1
			)`, table).Scan(&exists)
		if err != nil {
			t.Fatalf("query table %s: %v", table, err)
		}
		if !exists {
			t.Errorf("table %q not found after migration", table)
		}
	}
}

// TestMigrate_Idempotent verifies that calling Migrate twice does not error.
func TestMigrate_Idempotent(t *testing.T) {
	url := postgresURL(t)

	if err := db.Migrate(url); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if err := db.Migrate(url); err != nil {
		t.Fatalf("second Migrate (must be no-op): %v", err)
	}
}

// TestMigrate_Concurrent verifies that parallel calls are safe via the advisory lock.
func TestMigrate_Concurrent(t *testing.T) {
	url := postgresURL(t)

	const goroutines = 5
	var wg sync.WaitGroup
	errs := make([]error, goroutines)

	for i := range goroutines {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = db.Migrate(url)
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("goroutine %d: Migrate returned error: %v", i, err)
		}
	}
}
