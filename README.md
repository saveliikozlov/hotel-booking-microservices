# Hotel Booking System

Small Go-based hotel booking system split into three HTTP services:

- `hotel-service`: hotels, rooms, public room availability
- `booking-service`: bookings, booking lifecycle, overlap rules
- `guest-service`: guest profiles

The project is intentionally structured as a distributed-system example, but all three services use the same PostgreSQL database in this version.

## Quick Start

### Requirements

- Docker
- Docker Compose

### Start everything

```bash
docker compose up --build
```

This starts:

- PostgreSQL on `localhost:5432`
- HotelService on `localhost:5001`
- BookingService on `localhost:5002`
- GuestService on `localhost:5003`

The migration container applies the schema automatically before the services start.

### Stop everything

```bash
docker compose down
```

To remove the database volume as well:

```bash
docker compose down -v
```

## Service URLs

- HotelService: `http://localhost:5001`
- BookingService: `http://localhost:5002`
- GuestService: `http://localhost:5003`
- PostgreSQL: `postgres://booking:booking@localhost:5432/booking`

## Swagger UI

Swagger is enabled for all three services.

- HotelService: `http://localhost:5001/swagger`
- BookingService: `http://localhost:5002/swagger`
- GuestService: `http://localhost:5003/swagger`

`/swagger` redirects to `/swagger/index.html`, so both forms work.

## Suggested Manual Flow

Once the stack is up:

1. Open HotelService Swagger and inspect hotels and rooms.
2. Open GuestService Swagger and inspect existing guests.
3. Check room availability in HotelService for a future date range.
4. Create a booking in BookingService using an existing room and guest.
5. Check the same room again in HotelService and confirm it is now unavailable.
6. Confirm or cancel the booking in BookingService.
7. Check room availability again in HotelService.

## Seed Data

The migration seeds the database with demo data:

- Hotels:
  - `Grand Kyiv Hotel`
  - `Lviv Palace`
- Rooms:
  - `101` Single
  - `102` Double
  - `301` Suite
  - `201` Double
- Guests:
  - `Oleksii Melnyk`
  - `Mariia Koval`

## API Overview

### HotelService

Owns:

- hotels
- rooms
- public room availability endpoint

Main endpoints:

- `GET /api/hotels`
- `GET /api/hotels/{id}`
- `POST /api/hotels`
- `PUT /api/hotels/{id}`
- `DELETE /api/hotels/{id}`
- `GET /api/rooms`
- `GET /api/rooms/{id}`
- `GET /api/rooms/{id}/availability?checkIn=YYYY-MM-DD&checkOut=YYYY-MM-DD`
- `POST /api/rooms`
- `PUT /api/rooms/{id}`
- `DELETE /api/rooms/{id}`

### GuestService

Owns:

- guest profiles

Main endpoints:

- `GET /api/guests`
- `GET /api/guests/{id}`
- `GET /api/guests/by-email?email=...`
- `POST /api/guests`
- `PUT /api/guests/{id}`
- `DELETE /api/guests/{id}`

### BookingService

Owns:

- bookings
- booking lifecycle transitions
- booking overlap and hold rules

Main endpoints:

- `GET /api/bookings`
- `GET /api/bookings/{id}`
- `POST /api/bookings`
- `GET /api/bookings/availability?roomId=...&checkIn=YYYY-MM-DD&checkOut=YYYY-MM-DD`
- `PATCH /api/bookings/{id}/confirm`
- `PATCH /api/bookings/{id}/cancel`
- `PATCH /api/bookings/{id}/complete`
- `DELETE /api/bookings/{id}`

## Booking Rules

- A booking is created as `Pending`.
- Pending bookings expire after 5 minutes if not confirmed.
- Availability is blocked by:
  - `Confirmed` bookings
  - non-expired `Pending` bookings
- `Cancelled`, `Expired`, and `Completed` bookings do not block availability.
- A booking must reference:
  - an existing room
  - at least one existing guest
  - a guest count that does not exceed the room capacity

## Architecture

This repository keeps one Go module and three service entrypoints:

- [cmd/hotel-service/main.go](/Users/david/GolandProjects/booking/cmd/hotel-service/main.go)
- [cmd/booking-service/main.go](/Users/david/GolandProjects/booking/cmd/booking-service/main.go)
- [cmd/guest-service/main.go](/Users/david/GolandProjects/booking/cmd/guest-service/main.go)

Supporting code is grouped under `internal/`:

- `internal/hotel`
- `internal/booking`
- `internal/guest`
- `internal/platform`

Cross-service calls are synchronous HTTP:

- BookingService calls HotelService for room details.
- BookingService calls GuestService to validate guests.
- HotelService calls BookingService for booking-derived availability.

## Database

The shared schema is defined in [migrations/000001_init.up.sql](/Users/david/GolandProjects/booking/migrations/000001_init.up.sql).

Core tables:

- `hotels`
- `rooms`
- `guests`
- `bookings`
- `booking_guests`

Prices are stored in cents as integers.

## Running Tests

Unit tests:

```bash
go test ./...
```

Integration tests:

```bash
go test -tags=integration ./internal/booking ./internal/hotel
```

The integration tests use Testcontainers and require Docker.

## Notes

- The root `Dockerfile` is shared by all three services and selected via the `SERVICE` build arg from `docker-compose.yml`.
- This project is optimized for local development and architecture exploration rather than production deployment.
- The detailed domain description lives in [DOMAIN_OVERVIEW.md](/Users/david/GolandProjects/booking/DOMAIN_OVERVIEW.md).
