//go:build integration

package clickhouse

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/app"
)

func TestRepositoryQueriesAgainstClickHouse(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	client := integrationClickHouseClient(t, ctx)
	createAnalyticsTables(t, ctx, client)
	seedAnalyticsTables(t, ctx, client)
	repository := NewRepository(client)

	cities, err := repository.HotelsByCity(ctx)
	if err != nil {
		t.Fatalf("HotelsByCity: %v", err)
	}
	if len(cities) != 1 || cities[0].City != "Kyiv" || cities[0].HotelCount != 2 {
		t.Fatalf("HotelsByCity rows = %+v, want Kyiv with 2 active hotels", cities)
	}

	capacity, err := repository.HotelCapacity(ctx)
	if err != nil {
		t.Fatalf("HotelCapacity: %v", err)
	}
	if len(capacity) != 2 {
		t.Fatalf("HotelCapacity row count = %d, want 2 active hotels: %+v", len(capacity), capacity)
	}
	if capacity[0].HotelID != "h1" || capacity[0].HotelName != "Grand" || capacity[0].RoomCount != 1 || capacity[0].TotalCapacity != 4 {
		t.Fatalf("HotelCapacity first row = %+v, want latest h1 with one active room and capacity 4", capacity[0])
	}
	if capacity[1].HotelID != "h3" || capacity[1].RoomCount != 0 || capacity[1].TotalCapacity != 0 {
		t.Fatalf("HotelCapacity second row = %+v, want active h3 with no rooms", capacity[1])
	}

	roomPrices, err := repository.RoomPriceSummary(ctx)
	if err != nil {
		t.Fatalf("RoomPriceSummary: %v", err)
	}
	if len(roomPrices) != 1 {
		t.Fatalf("RoomPriceSummary row count = %d, want 1: %+v", len(roomPrices), roomPrices)
	}
	wantRoomPrice := app.RoomPriceSummary{
		RoomType:          "Double",
		RoomCount:         2,
		MinPriceCents:     9000,
		MaxPriceCents:     12000,
		AveragePriceCents: 10500,
	}
	if roomPrices[0] != wantRoomPrice {
		t.Fatalf("RoomPriceSummary row = %+v, want %+v", roomPrices[0], wantRoomPrice)
	}

	guestsSummary, err := repository.GuestsSummary(ctx)
	if err != nil {
		t.Fatalf("GuestsSummary: %v", err)
	}
	wantGuestsSummary := app.GuestsSummary{
		TotalGuests:             2,
		GuestsCreatedLast30Days: 1,
		UniqueEmailDomains:      2,
	}
	if guestsSummary != wantGuestsSummary {
		t.Fatalf("GuestsSummary = %+v, want %+v", guestsSummary, wantGuestsSummary)
	}

	type guestCount struct {
		Count int64 `json:"count"`
	}
	guests, err := query[guestCount](ctx, client, "SELECT toInt64(count()) AS count FROM guests FINAL WHERE is_deleted = 'false'")
	if err != nil {
		t.Fatalf("query guest fixture: %v", err)
	}
	if len(guests) != 1 || guests[0].Count != 2 {
		t.Fatalf("active guest count = %+v, want 2", guests)
	}
}

func integrationClickHouseClient(t *testing.T, ctx context.Context) *Client {
	t.Helper()

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "clickhouse/clickhouse-server:24.8.14.39",
			ExposedPorts: []string{"8123/tcp"},
			Env: map[string]string{
				"CLICKHOUSE_DB":                        "analytics",
				"CLICKHOUSE_USER":                      "analytics",
				"CLICKHOUSE_PASSWORD":                  "analytics",
				"CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT": "1",
			},
			WaitingFor: wait.ForHTTP("/ping").
				WithPort("8123/tcp").
				WithStartupTimeout(90 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start ClickHouse container: %v", err)
	}
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})

	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("ClickHouse host: %v", err)
	}
	port, err := container.MappedPort(ctx, "8123/tcp")
	if err != nil {
		t.Fatalf("ClickHouse port: %v", err)
	}
	client := NewClient(fmt.Sprintf("http://%s:%s", host, port.Port()), "analytics", "analytics", "analytics")
	if err := client.Ping(ctx); err != nil {
		t.Fatalf("ping ClickHouse: %v", err)
	}
	return client
}

func createAnalyticsTables(t *testing.T, ctx context.Context, client *Client) {
	t.Helper()

	statements := []string{
		`CREATE TABLE hotels (
			id String,
			name String,
			address String,
			city String,
			star_rating Int32,
			description String,
			replica_lsn Int64 DEFAULT 0,
			is_deleted String DEFAULT 'false'
		) ENGINE = ReplacingMergeTree(replica_lsn) ORDER BY id`,
		`CREATE TABLE rooms (
			id String,
			hotel_id String,
			room_number String,
			type String,
			price_per_night_cents Int32,
			max_guests Int32,
			replica_lsn Int64 DEFAULT 0,
			is_deleted String DEFAULT 'false'
		) ENGINE = ReplacingMergeTree(replica_lsn) ORDER BY id`,
		`CREATE TABLE guests (
			id String,
			first_name String,
			last_name String,
			email String,
			phone String,
			created_at DateTime64(6, 'UTC'),
			replica_lsn Int64 DEFAULT 0,
			is_deleted String DEFAULT 'false'
		) ENGINE = ReplacingMergeTree(replica_lsn) ORDER BY id`,
	}
	for _, statement := range statements {
		if _, err := client.execute(ctx, statement); err != nil {
			t.Fatalf("create analytics table: %v", err)
		}
	}
}

func seedAnalyticsTables(t *testing.T, ctx context.Context, client *Client) {
	t.Helper()

	statements := []string{
		`INSERT INTO hotels VALUES
			('h1', 'Old', '1 Main St', 'Lviv', 4, 'old version', 1, 'false'),
			('h1', 'Grand', '1 Main St', 'Kyiv', 5, 'current version', 2, 'false'),
			('h1', 'Grand', '1 Main St', 'Kyiv', 5, 'current version', 2, 'false'),
			('h2', 'Removed', '2 Main St', 'Odesa', 3, 'before delete', 1, 'false'),
			('h2', 'Removed', '2 Main St', 'Odesa', 3, 'deleted', 2, 'true'),
			('h3', 'Rooms Pending', '3 Main St', 'Kyiv', 3, 'active', 1, 'false')`,
		`INSERT INTO rooms VALUES
			('r1', 'h1', '101', 'Double', 10000, 2, 1, 'false'),
			('r1', 'h1', '101', 'Double', 12000, 4, 2, 'false'),
			('r1', 'h1', '101', 'Double', 12000, 4, 2, 'false'),
			('r2', 'h1', '102', 'Single', 7000, 1, 1, 'false'),
			('r2', 'h1', '102', 'Single', 7000, 1, 2, 'true'),
			('r3', 'h2', '201', 'Double', 9000, 2, 1, 'false')`,
		`INSERT INTO guests VALUES
			('g1', 'Old', 'Guest', 'old@example.com', '+10000000001', '2026-01-01 00:00:00.000000', 1, 'false'),
			('g1', 'Current', 'Guest', 'current@example.com', '+10000000001', '2026-01-02 00:00:00.000000', 2, 'false'),
			('g1', 'Current', 'Guest', 'current@example.com', '+10000000001', '2026-01-02 00:00:00.000000', 2, 'false'),
			('g2', 'Removed', 'Guest', 'removed@example.com', '+10000000002', '2026-01-01 00:00:00.000000', 1, 'false'),
			('g2', 'Removed', 'Guest', 'removed@example.com', '+10000000002', '2026-01-01 00:00:00.000000', 2, 'true')`,
		`INSERT INTO guests SELECT
			'g3', 'Recent', 'Guest', 'recent@another.test', '+10000000003',
			now64(6, 'UTC') - INTERVAL 1 DAY, toInt64(1), 'false'`,
	}
	for _, statement := range statements {
		if _, err := client.execute(ctx, statement); err != nil {
			t.Fatalf("seed analytics table: %v", err)
		}
	}
}
