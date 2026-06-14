create table notifications (
    id uuid primary key,
    booking_id uuid not null unique,
    status text not null check (status in ('Sent', 'FailedNeedsAttention')),
    delivered_at timestamptz,
    created_at timestamptz not null
);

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
