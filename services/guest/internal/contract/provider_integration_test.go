//go:build integration

package contract_test

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/app/metrics"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/migrate"
	httptransport "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/transport/http"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pact-foundation/pact-go/v2/models"
	"github.com/pact-foundation/pact-go/v2/provider"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const contractGuestID = "9c305db2-eed0-4d96-8f3d-d2f2d505c67e"
const missingContractGuestID = "cf21525f-1ca2-4d70-95dc-ef09835ea269"

func TestGuestServiceProviderContract(t *testing.T) {
	ctx := context.Background()
	pool := providerPostgresPool(t, ctx)
	repo := postgres.NewRepository(pool)
	service := app.NewService(repo, metrics.NoOp{})
	server := httptest.NewServer(httptransport.NewRouter(service))
	t.Cleanup(server.Close)

	pactPath, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "pacts", "GuestScoreService-GuestService.json"))
	if err != nil {
		t.Fatalf("resolve pact path: %v", err)
	}

	stateHandlers := models.StateHandlers{
		"the contract guest exists": func(setup bool, _ models.ProviderState) (models.ProviderStateResponse, error) {
			if !setup {
				return nil, nil
			}
			_, err := pool.Exec(ctx, `
				insert into guests (id, first_name, last_name, email, phone, created_at)
				values ($1, 'Contract', 'Guest', 'contract.guest@example.com', '+380501234567', '2026-07-19T12:00:00Z')
				on conflict (id) do update set
					first_name = excluded.first_name,
					last_name = excluded.last_name,
					email = excluded.email,
					phone = excluded.phone,
					created_at = excluded.created_at`, contractGuestID)
			return nil, err
		},
		"the contract guest does not exist": func(setup bool, _ models.ProviderState) (models.ProviderStateResponse, error) {
			if !setup {
				return nil, nil
			}
			_, err := pool.Exec(ctx, `delete from guests where id = $1`, missingContractGuestID)
			return nil, err
		},
	}

	verifier := provider.NewVerifier()
	if err := verifier.VerifyProvider(t, provider.VerifyRequest{
		ProviderBaseURL:      server.URL,
		Provider:             "GuestService",
		PactFiles:            []string{filepath.ToSlash(pactPath)},
		StateHandlers:        stateHandlers,
		DisableColoredOutput: true,
	}); err != nil {
		t.Fatalf("verify GuestService provider: %v", err)
	}
}

func providerPostgresPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	container, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("guest_provider_contract"),
		tcpostgres.WithUsername("guest"),
		tcpostgres.WithPassword("guest"),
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
