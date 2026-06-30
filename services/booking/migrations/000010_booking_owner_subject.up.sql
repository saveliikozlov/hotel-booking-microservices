alter table bookings
    add column owner_subject text not null default 'legacy-owner';

create index idx_bookings_owner_subject_created_at
    on bookings(owner_subject, created_at desc, id);
