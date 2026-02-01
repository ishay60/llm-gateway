import http from 'k6/http';
import { check, sleep } from 'k6';
import { Rate } from 'k6/metrics';

const errorRate = new Rate('errors');

// Stress test configuration - push the system to its limits
export const options = {
  stages: [
    { duration: '2m', target: 100 },   // Ramp up to 100 users
    { duration: '5m', target: 200 },   // Ramp up to 200 users
    { duration: '2m', target: 300 },   // Ramp up to 300 users
    { duration: '5m', target: 300 },   // Stay at 300 users
    { duration: '2m', target: 400 },   // Push to 400 users
    { duration: '5m', target: 400 },   // Stay at 400 users
    { duration: '5m', target: 0 },     // Ramp down
  ],
  thresholds: {
    http_req_duration: ['p(99)<30000'], // 99% of requests should be < 30s
    errors: ['rate<0.3'],               // Error rate < 30% under stress
  },
};

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const API_KEY = __ENV.API_KEY || 'test-api-key';

const headers = {
  'Content-Type': 'application/json',
  'Authorization': `Bearer ${API_KEY}`,
};

export default function() {
  // Vary the request payload slightly to test different cache scenarios
  const messages = [
    { role: 'user', content: `What is ${Math.floor(Math.random() * 100)} + ${Math.floor(Math.random() * 100)}?` },
  ];

  const payload = JSON.stringify({
    model: 'gpt-3.5-turbo',
    messages,
    'x-gateway': {
      cache: false, // Disable caching for stress test
    },
  });

  const response = http.post(`${BASE_URL}/v1/chat/completions`, payload, {
    headers,
    timeout: '60s',
  });

  const success = check(response, {
    'status is 200 or 429': (r) => r.status === 200 || r.status === 429,
  });

  errorRate.add(!success);

  // Random sleep between 0.1 and 1 second
  sleep(0.1 + Math.random() * 0.9);
}
