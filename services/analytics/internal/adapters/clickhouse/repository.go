package clickhouse

import (
	"context"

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
    toInt64(rooms.roomCount) AS roomCount,
    toInt64(rooms.totalCapacity) AS totalCapacity
FROM hotels FINAL AS h
LEFT JOIN (
    SELECT
        hotel_id,
        count() AS roomCount,
        sum(max_guests) AS totalCapacity
    FROM rooms FINAL
    WHERE is_deleted = 'false'
    GROUP BY hotel_id
) AS rooms ON rooms.hotel_id = h.id
WHERE h.is_deleted = 'false'
ORDER BY totalCapacity DESC, hotelName ASC`

func (r *Repository) HotelCapacity(ctx context.Context) ([]app.HotelCapacity, error) {
	return query[app.HotelCapacity](ctx, r.client, hotelCapacitySQL)
}
