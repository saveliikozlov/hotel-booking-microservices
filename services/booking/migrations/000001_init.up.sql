create extension if not exists pgcrypto;

create table bookings (
    id uuid primary key,
    room_id uuid not null,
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
    guest_id uuid not null,
    unique (booking_id, guest_id)
);

create index idx_bookings_room_dates on bookings(room_id, check_in_date, check_out_date);
create index idx_booking_guests_booking_id on booking_guests(booking_id);
create index idx_booking_guests_guest_id on booking_guests(guest_id);
