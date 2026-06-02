create extension if not exists pgcrypto;

create table hotels (
    id uuid primary key,
    name text not null,
    address text not null,
    city text not null,
    star_rating integer not null check (star_rating between 1 and 5),
    description text not null
);

create table rooms (
    id uuid primary key,
    hotel_id uuid not null references hotels(id) on delete restrict,
    room_number text not null,
    type text not null check (type in ('Single', 'Double', 'Suite', 'Deluxe')),
    price_per_night_cents integer not null check (price_per_night_cents > 0),
    max_guests integer not null check (max_guests > 0),
    unique (hotel_id, room_number)
);

create index idx_rooms_hotel_id on rooms(hotel_id);
