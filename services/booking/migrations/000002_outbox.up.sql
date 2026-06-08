create table outbox (
    id uuid primary key,
    event_type text not null,
    payload jsonb not null,
    created_at timestamptz not null,
    published_at timestamptz null,
    retry_count integer not null default 0 check (retry_count >= 0),
    traceparent text null,
    correlation_id text null
);

create index idx_outbox_unpublished on outbox (created_at, id)
where published_at is null;
