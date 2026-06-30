drop index if exists idx_bookings_owner_subject_created_at;

alter table bookings
    drop column if exists owner_subject;
