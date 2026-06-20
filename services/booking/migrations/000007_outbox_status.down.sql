drop index if exists idx_outbox_pending;
create index idx_outbox_unpublished on outbox (created_at, id) where published_at is null;
alter table outbox drop column status;
