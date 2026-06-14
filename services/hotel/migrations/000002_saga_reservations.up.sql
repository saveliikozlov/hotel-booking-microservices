create table room_reservations (
    id uuid primary key,
    booking_id uuid not null unique,
    room_id uuid not null references rooms(id) on delete restrict,
    check_in_date date not null,
    check_out_date date not null,
    status text not null check (status in ('Reserved', 'Released')),
    created_at timestamptz not null,
    check (check_out_date > check_in_date)
);

create index idx_room_reservations_active
    on room_reservations (room_id, check_in_date, check_out_date)
    where status = 'Reserved';

create table outbox (
    id uuid primary key,
    event_type text not null,
    exchange text not null,
    routing_key text not null,
    payload jsonb not null,
    created_at timestamptz not null,
    published_at timestamptz,
    retry_count integer not null default 0,
    traceparent text,
    correlation_id text
);

create index idx_outbox_unpublished on outbox (created_at) where published_at is null;
