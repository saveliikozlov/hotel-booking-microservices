#!/usr/bin/env bash
set -euo pipefail

: "${DATABASE_URL:?set DATABASE_URL to the booking Postgres connection string}"
: "${ALICE_TOKEN:?set ALICE_TOKEN to a shop-web access token for alice}"
: "${OTHER_TOKEN:?set OTHER_TOKEN to a shop-web access token for another user}"

decode_sub() {
	local token="$1"
	local payload
	payload="$(printf '%s' "$token" | cut -d. -f2 | tr '_-' '/+')"
	while ((${#payload} % 4 != 0)); do
		payload="${payload}="
	done
	payload="$(printf '%s' "$payload" | base64 --decode 2>/dev/null || printf '%s' "$payload" | base64 -d 2>/dev/null || printf '%s' "$payload" | base64 -D)"
	printf '%s' "$payload" | jq -r '.sub'
}

ALICE_SUBJECT="$(decode_sub "$ALICE_TOKEN")"
OTHER_SUBJECT="$(decode_sub "$OTHER_TOKEN")"

if [[ -z "$ALICE_SUBJECT" || "$ALICE_SUBJECT" == "null" ]]; then
	printf 'ALICE_TOKEN does not contain a sub claim\n' >&2
	exit 1
fi
if [[ -z "$OTHER_SUBJECT" || "$OTHER_SUBJECT" == "null" ]]; then
	printf 'OTHER_TOKEN does not contain a sub claim\n' >&2
	exit 1
fi
if [[ "$ALICE_SUBJECT" == "$OTHER_SUBJECT" ]]; then
	printf 'ALICE_TOKEN and OTHER_TOKEN must belong to different subjects\n' >&2
	exit 1
fi

psql "$DATABASE_URL" \
	-v ON_ERROR_STOP=1 \
	-v alice_subject="$ALICE_SUBJECT" \
	-v other_subject="$OTHER_SUBJECT" <<'SQL'
begin;

delete from booking_guests
where booking_id in (
  '11111111-1111-1111-1111-111111111111',
  '22222222-2222-2222-2222-222222222222'
);

delete from booking_sagas
where booking_id in (
  '11111111-1111-1111-1111-111111111111',
  '22222222-2222-2222-2222-222222222222'
);

delete from bookings
where id in (
  '11111111-1111-1111-1111-111111111111',
  '22222222-2222-2222-2222-222222222222'
);

insert into bookings (
  id,
  owner_subject,
  room_id,
  check_in_date,
  check_out_date,
  status,
  total_price_cents,
  created_at
) values
  (
    '11111111-1111-1111-1111-111111111111',
    :'alice_subject',
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1',
    '2099-08-01',
    '2099-08-03',
    'Confirmed',
    20000,
    now()
  ),
  (
    '22222222-2222-2222-2222-222222222222',
    :'other_subject',
    'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2',
    '2099-08-10',
    '2099-08-12',
    'Confirmed',
    20000,
    now()
  );

insert into booking_guests (id, booking_id, guest_id) values
  (
    '33333333-3333-3333-3333-333333333331',
    '11111111-1111-1111-1111-111111111111',
    '44444444-4444-4444-4444-444444444441'
  ),
  (
    '33333333-3333-3333-3333-333333333332',
    '22222222-2222-2222-2222-222222222222',
    '44444444-4444-4444-4444-444444444442'
  );

commit;
SQL

printf 'aliceBooking=11111111-1111-1111-1111-111111111111\n'
printf 'otherBooking=22222222-2222-2222-2222-222222222222\n'
