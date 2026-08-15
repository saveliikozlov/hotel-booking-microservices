import http from 'k6/http';
import { check } from 'k6';
import { Rate } from 'k6/metrics';

const baseURL = (__ENV.BASE_URL || '').replace(/\/+$/, '');
const authToken = __ENV.AUTH_TOKEN || '';
const vus = Math.max(1, Number.parseInt(__ENV.VUS || '30', 10) || 30);
const requestsPerSecond = Math.max(1, Number.parseInt(__ENV.RPS || '8', 10) || 8);
const duration = __ENV.DURATION || '3m';

const serverErrors = new Rate('http_5xx');
const rateLimited = new Rate('http_429');

export const options = {
  scenarios: {
    http_churn: {
      executor: 'constant-arrival-rate',
      rate: requestsPerSecond,
      timeUnit: '1s',
      duration,
      preAllocatedVUs: vus,
      maxVUs: vus,
    },
  },
  thresholds: {
    checks: ['rate==1'],
    http_5xx: ['rate==0'],
    http_429: ['rate==0'],
  },
  summaryTrendStats: ['avg', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
  discardResponseBodies: true,
};

export function setup() {
  if (!baseURL) {
    throw new Error('BASE_URL is required');
  }
  if (!authToken) {
    throw new Error('AUTH_TOKEN is required');
  }
}

export default function () {
  const response = http.get(`${baseURL}/api/rooms?limit=100&offset=0`, {
    headers: {
      Accept: 'application/json',
      Authorization: `Bearer ${authToken}`,
    },
    tags: { name: 'GET /api/rooms' },
  });

  serverErrors.add(response.status >= 500);
  rateLimited.add(response.status === 429);
  check(response, {
    'rooms request returns 200': (result) => result.status === 200,
  });
}
