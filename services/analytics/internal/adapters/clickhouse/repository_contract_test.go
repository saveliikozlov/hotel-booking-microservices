package clickhouse

import (
	"strings"
	"testing"
)

func TestAnalyticsQueriesPreserveClickHouseReadModelContracts(t *testing.T) {
	tests := []struct {
		name     string
		sql      string
		required []string
	}{
		{
			name: "hotels by city",
			sql:  hotelsByCitySQL,
			required: []string{
				"FROM hotels FINAL",
				"WHERE is_deleted = 'false'",
				"toInt64(count()) AS hotelCount",
			},
		},
		{
			name: "hotel capacity",
			sql:  hotelCapacitySQL,
			required: []string{
				"FROM hotels AS h FINAL",
				"FROM rooms FINAL",
				"WHERE h.is_deleted = 'false'",
				"WHERE is_deleted = 'false'",
				"toInt64(r.roomCount) AS roomCount",
				"toInt64(r.totalCapacity) AS totalCapacity",
			},
		},
		{
			name: "room price summary",
			sql:  roomPriceSummarySQL,
			required: []string{
				"FROM rooms FINAL",
				"WHERE is_deleted = 'false'",
				"toInt64(count()) AS roomCount",
				"toInt64(min(price_per_night_cents)) AS minPriceCents",
				"toInt64(max(price_per_night_cents)) AS maxPriceCents",
				"toInt64(round(avg(price_per_night_cents))) AS averagePriceCents",
			},
		},
		{
			name: "guests summary",
			sql:  guestsSummarySQL,
			required: []string{
				"FROM guests FINAL",
				"WHERE is_deleted = 'false'",
				"toInt64(count()) AS totalGuests",
				"toInt64(countIf(created_at >= now('UTC') - INTERVAL 30 DAY)) AS guestsCreatedLast30Days",
				"toInt64(uniqExactIf",
			},
		},
		{
			name: "guest booking summary",
			sql:  guestBookingSummarySQL,
			required: []string{
				"FROM booking_guests AS bg FINAL",
				"INNER JOIN bookings AS b FINAL",
				"WHERE bg.guest_id = %s",
				"bg.is_deleted = 'false'",
				"b.is_deleted = 'false'",
				"toInt64(countIf(b.status = 'Completed')) AS completedBookings",
				"toInt64(countIf(b.status IN ('Cancelled', 'Cancelling'))) AS cancelledBookings",
				"toInt64(countIf(b.created_at >= now('UTC') - INTERVAL 30 DAY)) AS recentBookings",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, clause := range test.required {
				if !strings.Contains(test.sql, clause) {
					t.Errorf("query missing required clause %q:\n%s", clause, test.sql)
				}
			}
			if strings.Contains(test.sql, "FINAL AS") {
				t.Errorf("FINAL must follow the table alias in ClickHouse syntax:\n%s", test.sql)
			}
		})
	}
}
