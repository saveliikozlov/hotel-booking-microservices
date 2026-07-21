// Drives authenticated traffic through ApiGateway -> GuestScoreService ->
// GuestService/HotelService while Chaos Mesh disrupts either downstream.
import http from 'k6/http';
import { check } from 'k6';
import { Rate } from 'k6/metrics';

function randomHex(length) {
  let value = '';
  while (value.length < length) {
    value += Math.floor(Math.random() * 16).toString(16);
  }
  return value.slice(0, length);
}

function randomItem(items) {
  return items[Math.floor(Math.random() * items.length)];
}

function parseJSON(response, description) {
  try {
    return response.json();
  } catch (_) {
    throw new Error(`${description} returned invalid JSON: HTTP ${response.status} ${response.body}`);
  }
}

const apiGatewayURL = (__ENV.API_GATEWAY_URL || 'http://localhost:8080').replace(/\/+$/, '');
const keycloakTokenURL = __ENV.KEYCLOAK_TOKEN_URL
  || 'https://keycloak.34.116.253.250.nip.io/realms/team-04/protocol/openid-connect/token';
const keycloakClientSecret = __ENV.KEYCLOAK_CLIENT_SECRET || '';
const keycloakUsername = __ENV.KEYCLOAK_USERNAME || 'alice';
const keycloakPassword = __ENV.KEYCLOAK_PASSWORD || 'alice';
const fallbackGuestIDs = (__ENV.GUEST_IDS || '')
  .split(',')
  .map((value) => value.trim())
  .filter(Boolean);

const serverErrors = new Rate('guest_score_5xx');
const degradedResponses = new Rate('guest_score_degraded');

export const options = {
  scenarios: {
    steady_guest_score_traffic: {
      executor: 'constant-arrival-rate',
      rate: Number(__ENV.RPS || 2),
      timeUnit: '1s',
      duration: __ENV.DURATION || '5m',
      preAllocatedVUs: 10,
      maxVUs: 30,
    },
  },
  thresholds: {
    checks: ['rate==1'],
    guest_score_5xx: ['rate==0'],
  },
  summaryTrendStats: ['avg', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
};

export function setup() {
  if (!keycloakClientSecret) {
    throw new Error('KEYCLOAK_CLIENT_SECRET is required');
  }

  const tokenResponse = http.post(
    keycloakTokenURL,
    {
      grant_type: 'password',
      client_id: 'shop-web',
      client_secret: keycloakClientSecret,
      username: keycloakUsername,
      password: keycloakPassword,
      scope: 'openid offline_access',
    },
    { headers: { 'Content-Type': 'application/x-www-form-urlencoded' } },
  );
  if (!check(tokenResponse, { 'obtained access token': (response) => response.status === 200 })) {
    throw new Error(`Failed to obtain access token: HTTP ${tokenResponse.status} ${tokenResponse.body}`);
  }

  const token = tokenResponse.json('access_token');
  const requestParams = {
    headers: {
      Accept: 'application/json',
      Authorization: `Bearer ${token}`,
    },
  };

  const roomsResponse = http.get(`${apiGatewayURL}/api/rooms?limit=500&offset=0`, requestParams);
  if (roomsResponse.status !== 200) {
    throw new Error(`Failed to discover rooms: HTTP ${roomsResponse.status} ${roomsResponse.body}`);
  }
  const rooms = parseJSON(roomsResponse, 'Rooms request').filter((room) => room.id);
  if (rooms.length === 0) {
    throw new Error('No rooms are available for the guest-score load test');
  }

  const bookingsResponse = http.get(`${apiGatewayURL}/api/bookings?limit=500&offset=0`, requestParams);
  if (bookingsResponse.status !== 200) {
    throw new Error(`Failed to discover booking guests: HTTP ${bookingsResponse.status} ${bookingsResponse.body}`);
  }
  const bookingGuestIDs = parseJSON(bookingsResponse, 'Bookings request')
    .flatMap((booking) => Array.isArray(booking.guestIds) ? booking.guestIds : []);
  const guestIDs = Array.from(new Set([...bookingGuestIDs, ...fallbackGuestIDs])).filter(Boolean);
  if (guestIDs.length === 0) {
    throw new Error('No guest IDs are available; create a booking or set GUEST_IDS');
  }

  return { token, rooms, guestIDs };
}

export default function (data) {
  const traceID = randomHex(32);
  const spanID = randomHex(16);
  const room = randomItem(data.rooms);
  const maxGuests = Math.max(1, Number(room.maxGuests) || 1);

  const response = http.post(
    `${apiGatewayURL}/guest-score/evaluate`,
    JSON.stringify({
      guestId: randomItem(data.guestIDs),
      roomId: room.id,
      guestCount: Math.floor(Math.random() * maxGuests) + 1,
      nights: Math.floor(Math.random() * 7) + 1,
    }),
    {
      headers: {
        Accept: 'application/json',
        Authorization: `Bearer ${data.token}`,
        'Content-Type': 'application/json',
        traceparent: `00-${traceID}-${spanID}-01`,
      },
      tags: { name: 'POST /guest-score/evaluate' },
    },
  );

  serverErrors.add(response.status >= 500);
  let degraded = false;
  if (response.status === 200) {
    degraded = Boolean(parseJSON(response, 'Guest-score request').degraded);
  }
  degradedResponses.add(degraded);

  console.log(
    `trace_id=${traceID} status=${response.status} degraded=${degraded} duration_ms=${response.timings.duration.toFixed(0)}`,
  );
  check(response, {
    'received an HTTP response': (result) => result.status !== 0,
    'request stayed authorized': (result) => result.status !== 401 && result.status !== 403,
    'guest-score request returns 200': (result) => result.status === 200,
  });
}
