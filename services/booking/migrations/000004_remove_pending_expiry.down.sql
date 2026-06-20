alter table bookings add column expires_at timestamptz;

update bookings
set expires_at = created_at + interval '5 minutes';

alter table bookings alter column expires_at set not null;
