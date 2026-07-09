CREATE TABLE IF NOT EXISTS team_04.hotels
(
    id String,
    name String,
    address String,
    city String,
    star_rating Int32,
    description String,
    replica_lsn Int64 DEFAULT 0,
    is_deleted String DEFAULT 'false'
)
ENGINE = ReplacingMergeTree(replica_lsn)
ORDER BY id;

CREATE TABLE IF NOT EXISTS team_04.rooms
(
    id String,
    hotel_id String,
    room_number String,
    type String,
    price_per_night_cents Int32,
    max_guests Int32,
    replica_lsn Int64 DEFAULT 0,
    is_deleted String DEFAULT 'false'
)
ENGINE = ReplacingMergeTree(replica_lsn)
ORDER BY id;

CREATE TABLE IF NOT EXISTS team_04.guests
(
    id String,
    first_name String,
    last_name String,
    email String,
    phone String,
    created_at DateTime64(6, 'UTC'),
    replica_lsn Int64 DEFAULT 0,
    is_deleted String DEFAULT 'false'
)
ENGINE = ReplacingMergeTree(replica_lsn)
ORDER BY id;
