create table guest_replica (
    id uuid primary key,
    first_name text not null default '',
    last_name text not null default '',
    email text not null default '',
    phone text not null default '',
    created_at timestamptz not null default now(),
    replica_lsn bigint not null,
    is_deleted boolean not null default false,
    updated_at timestamptz not null default now()
);
