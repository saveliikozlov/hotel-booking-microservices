alter table outbox add column exchange text not null default '';
alter table outbox add column routing_key text not null default '';

create table booking_sagas (
    id uuid primary key,
    booking_id uuid not null unique references bookings(id),
    correlation_id text not null,
    state text not null check (state in (
        'ValidatingGuests',
        'ReservingRoom',
        'SendingNotification',
        'Completed',
        'Compensating',
        'Cancelled',
        'CompletedWithNotificationFailure'
    )),
    reservation_id uuid,
    force_confirmation_failure boolean not null default false,
    failure_reason text,
    version integer not null default 0,
    created_at timestamptz not null,
    updated_at timestamptz not null
);

create index idx_booking_sagas_booking on booking_sagas (booking_id);
