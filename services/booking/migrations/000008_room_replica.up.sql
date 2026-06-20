create table room_replica (
    id uuid primary key,
    hotel_id uuid not null default '00000000-0000-0000-0000-000000000000',
    room_number text not null default '',
    type text not null default '',
    price_per_night_cents integer not null default 0,
    max_guests integer not null default 0,
    replica_lsn bigint not null,
    is_deleted boolean not null default false,
    updated_at timestamptz not null default now()
);
