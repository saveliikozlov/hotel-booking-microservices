create extension if not exists pgcrypto;

create table guests (
    id uuid primary key,
    first_name text not null,
    last_name text not null,
    email text not null unique,
    phone text not null,
    created_at timestamptz not null default now()
);
