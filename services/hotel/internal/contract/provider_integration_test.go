//go:build integration

package contract_test

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/app/metrics"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/migrate"
	httptransport "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/transport/http"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pact-foundation/pact-go/v2/models"
	"github.com/pact-foundation/pact-go/v2/provider"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	contractHotelID       = "d27184c8-6bbb-44fe-b4cb-ae3c30f168d2"
	contractRoomID        = "8d729b14-7dd3-4d64-8c72-24bc35fb25d3"
	missingContractRoomID = "ea37f34a-66c8-43b1-b852-d83251e2b491"
)

func TestHotelServiceProviderContract(t *testing.T) {
	ctx := context.Background()
	pool := providerPostgresPool(t, ctx)
	repo := postgres.NewRepository(pool)
	service := app.NewService(repo, metrics.NoOp{})
	server := httptest.NewServer(httptransport.NewRouter(service))
	t.Cleanup(server.Close)

	pactPath, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "pacts", "GuestScoreService-HotelService.json"))
	if err != nil {
		t.Fatalf("resolve pact path: %v", err)
	}

	stateHandlers := models.StateHandlers{
		"the contract room exists": func(setup bool, _ models.ProviderState) (models.ProviderStateResponse, error) {
			if !setup {
				return nil, nil
			}
			if _, err := pool.Exec(ctx, `
				insert into hotels (id, name, address, city, star_rating, description)
				values ($1, 'Contract Hotel', '1 Contract Street', 'Kyiv', 4, 'Provider verification fixture')
				on conflict (id) do update set
					name = excluded.name,
					address = excluded.address,
					city = excluded.city,
					star_rating = excluded.star_rating,
					description = excluded.description`, contractHotelID); err != nil {
				return nil, err
			}
			_, err := pool.Exec(ctx, `
				insert into rooms (id, hotel_id, room_number, type, price_per_night_cents, max_guests)
				values ($1, $2, 'C-101', 'Double', 12500, 2)
				on conflict (id) do update set
					hotel_id = excluded.hotel_id,
					room_number = excluded.room_number,
					type = excluded.type,
					price_per_night_cents = excluded.price_per_night_cents,
					max_guests = excluded.max_guests`, contractRoomID, contractHotelID)
			return nil, err
		},
		"the contract room does not exist": func(setup bool, _ models.ProviderState) (models.ProviderStateResponse, error) {
			if !setup {
				return nil, nil
			}
			_, err := pool.Exec(ctx, `delete from rooms where id = $1`, missingContractRoomID)
			return nil, err
		},
	}

	verifier := provider.NewVerifier()
	if err := verifier.VerifyProvider(t, provider.VerifyRequest{
		ProviderBaseURL:      server.URL,
		Provider:             "HotelService",
		PactFiles:            []string{filepath.ToSlash(pactPath)},
		StateHandlers:        stateHandlers,
		DisableColoredOutput: true,
	}); err != nil {
		t.Fatalf("verify HotelService provider: %v", err)
	}
}

func providerPostgresPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	container, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("hotel_provider_contract"),
		tcpostgres.WithUsername("hotel"),
		tcpostgres.WithPassword("hotel"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2)),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	connString, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	if err := migrate.Run(connString); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
