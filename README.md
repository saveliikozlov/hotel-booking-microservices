# Hotel Booking System

Go-based distributed hotel booking system split into five runtime services and
one infrastructure migrator:

- `hotel-service`: hotels, rooms, and room reservations
- `booking-service`: bookings and orchestration of the booking saga
- `guest-service`: guest profiles and saga guest validation
- `notification-service`: confirmation delivery after a booking is confirmed
- `analytics-service`: ClickHouse-backed OLAP read endpoints
- `topology-migrator`: declares RabbitMQ exchanges, queues, bindings, and DLQs

The services use separate PostgreSQL databases and coordinate booking creation
through RabbitMQ. Booking, Guest, and Hotel use Transactional Outboxes for
reliable message publication. Notification is stateless and uses RabbitMQ
publisher confirms before acknowledging commands.

## Deployment (Kubernetes / GKE)

The services are deployed to a Google Kubernetes Engine cluster in the
`team-04` namespace and are publicly accessible over HTTP.

Public URLs:

- BookingService: `http://booking-team-04.34.116.253.250.nip.io`
- GuestService: `http://guest-team-04.34.116.253.250.nip.io`
- HotelService: `http://hotel-team-04.34.116.253.250.nip.io`
- NotificationService: `http://notification-team-04.34.116.253.250.nip.io`
- AnalyticsService: `http://team-04.analytics.34.116.253.250.nip.io`

Readiness probes:

```bash
curl http://booking-team-04.34.116.253.250.nip.io/readyz
curl http://guest-team-04.34.116.253.250.nip.io/readyz
curl http://hotel-team-04.34.116.253.250.nip.io/readyz
curl http://notification-team-04.34.116.253.250.nip.io/readyz
curl http://team-04.analytics.34.116.253.250.nip.io/readyz
```

For Booking, Guest, Hotel, and Analytics, `/readyz` checks database connectivity.
Notification is stateless, so its readiness endpoint reports process readiness.
All services also expose `/healthz` for liveness.

### Team

- Savelii Kozlov
- David Kovalenko

### How to trigger a new deploy

Pushes to the `develop` branch run the unified
[service CI/CD workflow](.github/workflows/deploy.yml) when relevant files
change. Reusable workflows provide the common CI, image build, topology gate,
and service deployment jobs.

Push to any other branch run CI when relevant files change. A qualifying push
to `develop` also builds and deploys the affected service:

1. **CI** - builds the module, checks formatting, runs `staticcheck`, unit and
   integration tests, and runs `gosec`.
2. **Build and push** - builds affected service images and pushes commit-SHA
   and `latest` tags to Google Artifact Registry.
3. **RabbitMQ topology** - builds and deploys the topology migrator when its
   sources change; otherwise it verifies the existing release. Messaging
   service rollouts wait for this gate. Analytics does not depend on it.
4. **Deploy** - runs an atomic `helm upgrade --install` in `team-04`, applies
   database migrations where enabled, updates the image, and waits for the
   rollout. Deployments are serialized per service.

To deploy a new version, merge or push the changes to `develop`:

```bash
git checkout develop
git pull
# ... make changes ...
git commit -am "your change"
git push origin develop
```

The generic service chart lives in [helm/service](helm/service), and RabbitMQ
topology is managed by [helm/topology](helm/topology). Per-service overrides
are in `services/<service>/helm-values.yaml`. Maintenance mode for the stateful
HTTP services can be changed with
[.github/workflows/toggle-maintenance.yml](.github/workflows/toggle-maintenance.yml).

## Quick Start

### Requirements

- Go 1.26 for running tests outside containers
- Docker
- Docker Compose

### Start everything

```bash
docker compose up --build
```

This starts:

- Hotel PostgreSQL on `localhost:5431`
- Booking PostgreSQL on `localhost:5432`
- Guest PostgreSQL on `localhost:5433`
- RabbitMQ on `localhost:5672`
- RabbitMQ Management UI on `http://localhost:15672` (`guest` / `guest`)
- OpenTelemetry Collector on `localhost:4317`
- HotelService on `localhost:5001`
- BookingService on `localhost:5002`
- GuestService on `localhost:5003`
- NotificationService on `localhost:5004`

Migration containers apply each service's database schema before startup. The
topology migrator declares the RabbitMQ topology before message consumers
start. The local OpenTelemetry Collector writes received logs, metrics, and
traces to its debug exporter.

### Stop everything

```bash
docker compose down
```

To remove all three database volumes as well:

```bash
docker compose down -v
```

## Swagger UI

Swagger is enabled for the three resource-oriented HTTP APIs:

- HotelService: `http://localhost:5001/swagger`
- BookingService: `http://localhost:5002/swagger`
- GuestService: `http://localhost:5003/swagger`

`/swagger` redirects to `/swagger/index.html`, so both forms work.
NotificationService exposes only health endpoints and consumes saga commands
from RabbitMQ; it has no Swagger API.

## API Overview

### HotelService

Owns:

- hotels
- rooms
- room reservations created or released by the booking saga

Main HTTP endpoints:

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

Room reservation and release operations are internal saga commands consumed
from RabbitMQ rather than public HTTP endpoints.

### GuestService

Owns:

- guest profiles
- processed-message records used for idempotent saga handling

Main HTTP endpoints:

- `GET /api/guests`
- `GET /api/guests/{id}`
- `GET /api/guests/by-email?email=...`
- `POST /api/guests`
- `POST /api/guests/exists`
- `PUT /api/guests/{id}`
- `DELETE /api/guests/{id}`

Guest validation for booking creation is performed asynchronously through the
`saga.validate-guests` command.

### BookingService

Owns:

- bookings
- booking saga state
- booking lifecycle transitions
- booking overlap rules

Main endpoints:

- `GET /api/bookings`
- `GET /api/bookings/{id}`
- `POST /api/bookings`
- `GET /api/bookings/availability?roomId=...&checkIn=YYYY-MM-DD&checkOut=YYYY-MM-DD`
- `PATCH /api/bookings/{id}/cancel`
- `PATCH /api/bookings/{id}/complete`
- `DELETE /api/bookings/{id}`

`POST /api/bookings` returns `202 Accepted` with a `Pending` booking and starts
the saga. Clients poll `GET /api/bookings/{id}` for booking and saga state.
Confirmation is automatic; there is no public manual-confirm endpoint.

## Booking Rules

- A booking is created as `Pending` together with saga state and an Outbox
  command in one database transaction.
- Booking creation reads the local `room_replica` table to validate the room,
  enforce capacity, and calculate the total price.
- Guest validation, room reservation, confirmation notification, and saga
  completion run asynchronously through RabbitMQ.
- Availability is blocked by `Pending`, `Cancelling`, and `Confirmed` bookings.
- `Cancelled`, `Expired`, and `Completed` bookings do not block availability.
- A room reservation is created only after all guests are validated.
- Guest or room validation failure cancels the pending booking.
- Confirmation is the saga pivot. A failure after room reservation but before
  confirmation triggers `ReleaseRoom` compensation.
- Notification is post-pivot: its failure is retried or dead-lettered and never
  cancels an already confirmed booking.
- Duplicate saga deliveries are ignored using durable processed-message tables.

The complete flow, state machine, compensation rules, and message contracts are
documented in [saga/design/saga-design.md](saga/design/saga-design.md).

## Architecture

This repository is one Go module with service-first folders:

- [services/hotel/cmd/hotel-service/main.go](services/hotel/cmd/hotel-service/main.go)
- [services/booking/cmd/booking-service/main.go](services/booking/cmd/booking-service/main.go)
- [services/guest/cmd/guest-service/main.go](services/guest/cmd/guest-service/main.go)
- [services/notification/cmd/notification-service/main.go](services/notification/cmd/notification-service/main.go)
- [services/topology-migrator](services/topology-migrator)

The stateful services follow a lightweight ports/adapters structure:

- `internal/app`: domain types, use cases, ports, validation, and saga decisions
- `internal/adapters`: PostgreSQL repositories, RabbitMQ adapters, and HTTP clients
- `internal/transport/http`: HTTP handlers and error mapping

Shared infrastructure and message contracts live under [shared](shared).

BookingService is the saga orchestrator. It owns `booking_sagas`, sends commands,
and advances the state machine from reply events. GuestService validates guests
from its own database, HotelService reserves or releases rooms in its own
database, and NotificationService performs the post-confirmation action.

BookingService no longer reads HotelService synchronously for authoritative
booking price and capacity checks. Debezium streams room and guest changes
through Kafka, and BookingService projects them into its own `room_replica` and
`guest_replica` tables. Saga steps also avoid synchronous peer reads; commands
carry the data each participant needs.

Assignment 8 adds one deliberate synchronous decision point before the saga:
BookingService calls GuestScoreService, and GuestScoreService fans out in
parallel to GuestService and HotelService to compute an account-age and room-risk
score. Approved bookings continue into the saga. Prepayment-required or declined
bookings stop before any booking row or room reservation is created.

Room reads are eventually consistent. During cold start, a room that has not
yet arrived in `room_replica` is returned as `404`; there is no HTTP fallback to
HotelService. Replica database failures return `503 replica_unavailable`.

Booking, Guest, and Hotel publish saga events with Transactional Outboxes. Their
RabbitMQ connections reconnect after broker interruptions, consumers restart
with exponential backoff, and publisher-confirm failures are retried. Outbox
rows are `pending`, `published`, or `dead`; rows are parked as `dead` after ten
failed publish attempts and exposed separately for operator recovery. Consumer
failures are retried and then routed to service-specific DLQs.

OpenTelemetry propagates trace and correlation context across HTTP, PostgreSQL,
RabbitMQ, Outbox publication, and saga processing. The repository includes
Grafana dashboards for service telemetry, messaging health, and saga progress
under [observability](observability).

## CDC Replication and Consistency

### Why CDC uses Kafka instead of RabbitMQ

HotelService and GuestService never know they are being replicated. Debezium
reads their WAL (just log of every data change in db) and streams every committed
row change to Kafka — including the initial snapshot and any writes that happen 
outside the saga flow. Main point: we get a full, ordered history of the database 
without touching the source service at all.

RabbitMQ delivers and discards — once a message is consumed it is gone. A new
consumer added later cannot replay history. Kafka keeps messages as a persistent
log, so BookingService and ClickHouse can each read the full history independently.
RabbitMQ is designed for services to talk to each other on purpose — a service
sends a message because it decided to. HotelService has no reason to announce
every room price edit to the rest of the system, so it never does. If we tried
to replicate hotel data over RabbitMQ, we would have to modify HotelService to
publish every table change, which breaks main point: the source service
would now need to know who is consuming its data and why.

### Accepted eventual-consistency anomaly

When a hotel manager updates a room price in HotelService, the change reaches
BookingService a few (or who knows how much) seconds later, after Debezium reads 
the WAL, Kafka delivers the event, and the projector writes to `room_replica`.
A booking created in that window will use the old price.

We accept this, speed of sync is the trade-off. The LSN guard means
an old event can never overwrite a newer replica row, but it does not shorten
the replication lag itself. If `room_replica` is empty on start, we return `404`.
There is no HTTP fallback from BookingService to HotelService for the
authoritative room read.

### Removed coupling and replica flows

BookingService's synchronous HotelService room lookup was removed. Booking
creation and availability checks now read the local `room_replica`.
BookingService also has `guest_replica` from GuestService CDC; guest
validation itself remains an asynchronous RabbitMQ saga command.

| Kafka topic                    | BookingService read model | ClickHouse table |
|--------------------------------|---------------------------|------------------|
| `team-04.hotel.public.hotels`  | No need :)                | `hotels`         |
| `team-04.hotel.public.rooms`   | `room_replica`            | `rooms`          |
| `team-04.guests.public.guests` | `guest_replica`           | `guests`         |


### Processing guarantees with multiple pods

The projector is at-least-once. The shared consumer in `shared/cdc/consumer.go` sets
`EnableAutoCommit=false` and doesn't commit the Kafka offset until Project has returned
successfully. If a pod dies in the window between projecting and committing, the
offset stays put, so when it restarts Kafka hands it the same message again and
it gets projected a second time. Nothing gets lost, however, some things can be seen twice.

Two things stop that "twice" from corrupting data:

- The first is the LSN guard, which makes the upsert idempotent. Every replica row
keeps the Debezium `__lsn` in `replica_lsn`, and the upsert only writes when the incoming
LSN is newer: `... on conflict (id) do update set ... where excluded.replica_lsn > room_replica.replica_lsn`.
A redelivered or out-of-order event always carries an LSN that's <= what's already stored, so
the `WHERE` fails and nothing changes. Replay an old "price = 100" event over a newer "price = 120"
row and it just bounces off. Arrival order doesn't matter here, only the LSN does,
*that's what keeps us from losing updates*.


- The second is the `Kafka consumer group`, which keeps two pods off the same work.
All the BookingService pods share one GroupID, and Kafka hands each partition to exactly
one pod in that group, so two pods never touch the same partition at the same time.
Scale up, or lose a pod, and Kafka reshuffles the partitions to whoever's left, picking up
from the last committed offset. More pods means more partitions running in
parallel — more throughput, not double work.

So at-least-once delivery can still redeliver a message, but the LSN guard makes reprocessing
it a no-op and the consumer group stops two pods from racing on the same partition.
That's what lets us run several replicas without stepping on each other.

### Replication slot and WAL growth

Debezium reads each source database through a PostgreSQL replication slot.
The slot is basically a bookmark: "Debezium has read up to here." Postgres holds every
WAL change past that bookmark until the slot confirms it's been read, which is what
lets the projector go down and still catch up later without dropping anything.

The trouble is when our side stops reading for a long stretch, say the projector's
dead or the Debezium source is broken. The bookmark stops moving, so Postgres
keeps piling up WAL it isn't allowed to throw away. That WAL sits on the
database's disk, and once the disk fills, the source database
can't write anymore and falls over.

So a CDC outage on our side can take down a source service that doesn't even know
we exist. That's the part that bites: a dead projector isn't a "stale replica" we
can shrug off until later. Someone has to restart it and delete the old slots it left behind.

### AnalyticsService

Read-only OLAP service over ClickHouse, deployed at
`http://team-04.analytics.34.116.253.250.nip.io`. It only reads — never writes to
ClickHouse. Every query uses `FINAL` and filters `is_deleted = 'false'`.

| Endpoint | Returns |
|----------|---------|
| `GET /analytics/hotels-by-city` | Hotel count grouped by city |
| `GET /analytics/hotel-capacity` | Total room capacity per hotel |
| `GET /analytics/room-price-summary` | Room price aggregates |
| `GET /analytics/guests-summary` | Guest totals (repeat vs new) |

## Database

Each stateful service owns a separate PostgreSQL database and migration history:

- HotelService: [services/hotel/migrations](services/hotel/migrations)
- GuestService: [services/guest/migrations](services/guest/migrations)
- BookingService: [services/booking/migrations](services/booking/migrations)

In Kubernetes, connection strings come from the `hotel-db`, `guest-db`, and
`booking-db` Secrets. In Docker Compose, each database runs in its own Postgres
container and volume. NotificationService is stateless and has no database.

Booking owns bookings and saga state, Hotel owns room reservations, and each
stateful message producer owns its Outbox and processed-message records. Prices
are stored as integer cents. BookingService additionally owns the LSN-guarded
`room_replica` and `guest_replica` read models populated from Kafka CDC messages.

## Running Tests

Unit tests:

```bash
go test ./...
```

Integration tests:

```bash
go test -tags=integration -p 1 ./...
```

Integration tests use Testcontainers for PostgreSQL and RabbitMQ and require
Docker. CI additionally runs formatting checks, `staticcheck`, and `gosec`.
