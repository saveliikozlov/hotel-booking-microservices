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

create table guests (
    id uuid primary key,
    first_name text not null,
    last_name text not null,
    email text not null unique,
    phone text not null,
    created_at timestamptz not null default now()
);

create table bookings (
    id uuid primary key,
    room_id uuid not null references rooms(id) on delete restrict,
    check_in_date date not null,
    check_out_date date not null,
    status text not null check (status in ('Pending', 'Confirmed', 'Cancelled', 'Expired', 'Completed')),
    total_price_cents integer not null check (total_price_cents >= 0),
    created_at timestamptz not null default now(),
    expires_at timestamptz not null,
    check (check_out_date > check_in_date)
);

create table booking_guests (
    id uuid primary key,
    booking_id uuid not null references bookings(id) on delete cascade,
    guest_id uuid not null references guests(id) on delete restrict,
    unique (booking_id, guest_id)
);

create index idx_rooms_hotel_id on rooms(hotel_id);
create index idx_bookings_room_dates on bookings(room_id, check_in_date, check_out_date);
create index idx_booking_guests_booking_id on booking_guests(booking_id);
create index idx_booking_guests_guest_id on booking_guests(guest_id);

insert into hotels (id, name, address, city, star_rating, description) values
('11111111-1111-1111-1111-111111111111', 'Grand Kyiv Hotel', 'Khreshchatyk Street 1', 'Kyiv', 5, 'Central Kyiv hotel for business and leisure stays.'),
('22222222-2222-2222-2222-222222222222', 'Lviv Palace', 'Svobody Avenue 10', 'Lviv', 4, 'Historic hotel near the old city center.');

insert into rooms (id, hotel_id, room_number, type, price_per_night_cents, max_guests) values
('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1', '11111111-1111-1111-1111-111111111111', '101', 'Single', 550000, 1),
('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2', '11111111-1111-1111-1111-111111111111', '102', 'Double', 800000, 2),
('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa3', '11111111-1111-1111-1111-111111111111', '301', 'Suite', 1600000, 4),
('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb1', '22222222-2222-2222-2222-222222222222', '201', 'Double', 700000, 2);

insert into guests (id, first_name, last_name, email, phone) values
('33333333-3333-3333-3333-333333333333', 'Oleksii', 'Melnyk', 'oleksii.melnyk@example.com', '+380501112233'),
('44444444-4444-4444-4444-444444444444', 'Mariia', 'Koval', 'mariia.koval@example.com', '+380672223344');
