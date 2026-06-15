update bookings
set status = 'Pending'
where status = 'Cancelling';

alter table bookings drop constraint bookings_status_check;

alter table bookings add constraint bookings_status_check
check (status in ('Pending', 'Confirmed', 'Cancelled', 'Expired', 'Completed'));
