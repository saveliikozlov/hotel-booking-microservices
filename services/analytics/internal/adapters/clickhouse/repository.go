package clickhouse

import (
	"context"
	"fmt"
	"strings"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/app"
)

type Repository struct {
	client *Client
}

func NewRepository(client *Client) *Repository {
	return &Repository{client: client}
}

const hotelsByCitySQL = `SELECT
    city AS city,
    toInt64(count()) AS hotelCount
FROM hotels FINAL
WHERE is_deleted = 'false'
GROUP BY city
ORDER BY hotelCount DESC, city ASC`

func (r *Repository) HotelsByCity(ctx context.Context) ([]app.HotelsByCity, error) {
	return query[app.HotelsByCity](ctx, r.client, hotelsByCitySQL)
}

const hotelCapacitySQL = `SELECT
    h.id AS hotelId,
    h.name AS hotelName,
    h.city AS city,
    toInt64(r.roomCount) AS roomCount,
    toInt64(r.totalCapacity) AS totalCapacity
FROM hotels AS h FINAL
LEFT JOIN (
    SELECT
        hotel_id,
        count() AS roomCount,
        sum(max_guests) AS totalCapacity
    FROM rooms FINAL
    WHERE is_deleted = 'false'
    GROUP BY hotel_id
) AS r ON r.hotel_id = h.id
WHERE h.is_deleted = 'false'
ORDER BY totalCapacity DESC, hotelName ASC`

func (r *Repository) HotelCapacity(ctx context.Context) ([]app.HotelCapacity, error) {
	return query[app.HotelCapacity](ctx, r.client, hotelCapacitySQL)
}

const roomPriceSummarySQL = `SELECT
    type AS roomType,
    toInt64(count()) AS roomCount,
    toInt64(min(price_per_night_cents)) AS minPriceCents,
    toInt64(max(price_per_night_cents)) AS maxPriceCents,
    toInt64(round(avg(price_per_night_cents))) AS averagePriceCents
FROM rooms FINAL
WHERE is_deleted = 'false'
GROUP BY type
ORDER BY roomCount DESC, roomType ASC`

func (r *Repository) RoomPriceSummary(ctx context.Context) ([]app.RoomPriceSummary, error) {
	return query[app.RoomPriceSummary](ctx, r.client, roomPriceSummarySQL)
}

const guestsSummarySQL = `SELECT
    toInt64(count()) AS totalGuests,
    toInt64(countIf(created_at >= now('UTC') - INTERVAL 30 DAY)) AS guestsCreatedLast30Days,
    toInt64(uniqExactIf(
        lower(arrayElement(splitByChar('@', email), 2)),
        position(email, '@') > 0
    )) AS uniqueEmailDomains
FROM guests FINAL
WHERE is_deleted = 'false'`

func (r *Repository) GuestsSummary(ctx context.Context) (app.GuestsSummary, error) {
	rows, err := query[app.GuestsSummary](ctx, r.client, guestsSummarySQL)
	if err != nil {
		return app.GuestsSummary{}, err
	}
	if len(rows) != 1 {
		return app.GuestsSummary{}, fmt.Errorf("guests summary returned %d rows", len(rows))
	}
	return rows[0], nil
}

const guestBookingSummarySQL = `SELECT
    %s AS guestId,
    toInt64(countIf(b.status = 'Completed')) AS completedBookings,
    toInt64(countIf(b.status IN ('Cancelled', 'Cancelling'))) AS cancelledBookings,
    toInt64(countIf(b.created_at >= now('UTC') - INTERVAL 30 DAY)) AS recentBookings
FROM booking_guests AS bg FINAL
INNER JOIN bookings AS b FINAL ON b.id = bg.booking_id
WHERE bg.guest_id = %s
  AND bg.is_deleted = 'false'
  AND b.is_deleted = 'false'`

func (r *Repository) GuestBookingSummary(ctx context.Context, guestID string) (app.GuestBookingSummary, error) {
	quotedGuestID := clickHouseString(guestID)
	rows, err := query[app.GuestBookingSummary](ctx, r.client, fmt.Sprintf(guestBookingSummarySQL, quotedGuestID, quotedGuestID))
	if err != nil {
		return app.GuestBookingSummary{}, err
	}
	if len(rows) != 1 {
		return app.GuestBookingSummary{}, fmt.Errorf("guest booking summary returned %d rows", len(rows))
	}
	return rows[0], nil
}

func clickHouseString(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
