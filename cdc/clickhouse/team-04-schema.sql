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

CREATE TABLE IF NOT EXISTS team_04.bookings
(
    id String,
    owner_subject String,
    room_id String,
    check_in_date String,
    check_out_date String,
    status String,
    total_price_cents Int32,
    created_at DateTime64(6, 'UTC'),
    replica_lsn Int64 DEFAULT 0,
    is_deleted String DEFAULT 'false'
)
ENGINE = ReplacingMergeTree(replica_lsn)
ORDER BY id;

CREATE TABLE IF NOT EXISTS team_04.booking_guests
(
    booking_id String,
    guest_id String,
    replica_lsn Int64 DEFAULT 0,
    is_deleted String DEFAULT 'false'
)
ENGINE = ReplacingMergeTree(replica_lsn)
ORDER BY (booking_id, guest_id);
