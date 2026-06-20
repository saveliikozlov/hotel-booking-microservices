create table processed_messages (
    message_id uuid primary key,
    message_type text not null,
    processed_at timestamptz not null default now()
);
