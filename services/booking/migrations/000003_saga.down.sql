drop table if exists booking_sagas;
alter table outbox drop column if exists routing_key;
alter table outbox drop column if exists exchange;
