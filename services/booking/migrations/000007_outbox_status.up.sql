-- Track an explicit lifecycle for every outbox row so messages that exhaust
-- their publish retries are parked as 'dead' instead of silently lingering as
-- unpublished forever (which inflated the pending gauge and stranded sagas).
alter table outbox
    add column status text not null default 'pending'
    check (status in ('pending', 'published', 'dead'));

-- Reconcile existing rows with the new column.
update outbox set status = 'published' where published_at is not null;

-- Park rows abandoned by the old retry_count >= 10 cap so the pending gauge can
-- reach zero. These were never published and the worker no longer retries them.
update outbox set status = 'dead' where published_at is null and retry_count >= 10;

-- The unpublished-work index now keys off status.
drop index if exists idx_outbox_unpublished;
create index idx_outbox_pending on outbox (created_at, id) where status = 'pending';
