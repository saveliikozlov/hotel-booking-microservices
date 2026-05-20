# Hotel Booking System

Small Go-based hotel booking system split into three HTTP services:

- `hotel-service`: hotels and rooms
- `booking-service`: bookings, booking lifecycle, overlap rules
- `guest-service`: guest profiles

The project is intentionally structured as a distributed-system example, but all three services use the same PostgreSQL database in this version.

## Deployment (Kubernetes / GKE)

The `booking-service` is deployed to a Google Kubernetes Engine cluster and is
publicly accessible over the internet.

**Public URL:** http://booking-team-04.34.118.114.176.nip.io

Health check (returns `200 OK`):

```bash
curl http://booking-team-04.34.118.114.176.nip.io/readyz # Should be ready
```

### Team

- Savelii Kozlov
- David Kovalenko


### How to trigger a new deploy

Every push to the `develop` branch runs
[.github/workflows/deploy-booking.yml](.github/workflows/deploy-booking.yml),
which deploys automatically with no manual steps:

1. **CI** — builds and tests the Go code (`go build`, `go fmt`, `staticcheck`,
   `gosec`, `go test -cover`).
2. **Build & push** — builds the Docker image and pushes it to Google Artifact
   Registry, tagged with the commit SHA.
3. **Deploy** — runs `helm upgrade --install` against the GKE cluster, updating
   the Deployment image to the new SHA and waiting for the rollout to finish.

To deploy a new version, push (or merge) your changes to `develop`:

```bash
git checkout develop
git pull
# ... make changes ...
git commit -am "your change"
git push origin develop
```

The Kubernetes manifests live in [helm/service](helm/service); per-service
overrides (replica count, ports, ingress host) are in
[services/booking/helm-values.yaml](services/booking/helm-values.yaml).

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

## Swagger UI

Swagger is enabled for all three services.

- HotelService: `http://localhost:5001/swagger`
- BookingService: `http://localhost:5002/swagger`
- GuestService: `http://localhost:5003/swagger`

`/swagger` redirects to `/swagger/index.html`, so both forms work.

## API Overview

### HotelService

Owns:

- hotels
- rooms

Main endpoints:

- `GET /api/hotels`
- `GET /api/hotels/{id}`
- `POST /api/hotels`
- `PUT /api/hotels/{id}`
- `DELETE /api/hotels/{id}`
- `GET /api/rooms`
- `GET /api/rooms/{id}`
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

This repository keeps one Go module with service-first folders:

- [services/hotel/cmd/hotel-service/main.go](services/hotel/cmd/hotel-service/main.go)
- [services/booking/cmd/booking-service/main.go](services/booking/cmd/booking-service/main.go)
- [services/guest/cmd/guest-service/main.go](services/guest/cmd/guest-service/main.go)

Each service follows the same lightweight ports/adapters flow:

- `internal/app`: domain types, use cases, ports, validation
- `internal/adapters`: Postgres repositories and HTTP clients
- `internal/transport/http`: HTTP handlers and error mapping

Shared infrastructure lives under [shared/platform](shared/platform).

Cross-service calls are synchronous HTTP:

- BookingService calls HotelService for room details.
- BookingService calls GuestService to validate guests.

Room availability is owned by BookingService (`GET /api/bookings/availability`).
HotelService no longer proxies it, so there is no circular dependency between
the two services.

**Pragmatic shortcuts:** The shared PostgreSQL database and synchronous HTTP calls
between services are deliberate simplifications for this learning context, not a
recommended target architecture. In production you would typically use separate
databases per service and asynchronous messaging. One concrete consequence of the
shared DB is the `rooms` row lock acquired inside `CreatePending`: BookingService
locks the room row for the duration of the overlap check + insert to prevent
double-booking races, which is only possible because both services share the same
database.

## Database

The shared schema is defined in [migrations/000001_init.up.sql](migrations/000001_init.up.sql).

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
go test -tags=integration ./services/booking/internal/adapters/postgres ./services/hotel/internal/adapters/postgres
```

The integration tests use Testcontainers and require Docker.