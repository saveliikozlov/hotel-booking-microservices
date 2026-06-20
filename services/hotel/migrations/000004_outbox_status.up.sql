-- Track an explicit lifecycle so messages that exhaust their publish retries
-- are parked as 'dead' instead of lingering forever as unpublished.
alter table outbox
    add column status text not null default 'pending'
    check (status in ('pending', 'published', 'dead'));

update outbox set status = 'published' where published_at is not null;
update outbox set status = 'dead' where published_at is null and retry_count >= 10;

drop index if exists idx_outbox_unpublished;
create index idx_outbox_pending on outbox (created_at, id) where status = 'pending';
