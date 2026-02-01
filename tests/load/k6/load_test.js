import http from 'k6/http';
import { check, sleep } from 'k6';
import { Rate, Trend } from 'k6/metrics';

// Custom metrics
const errorRate = new Rate('errors');
const chatCompletionDuration = new Trend('chat_completion_duration');

// Test configuration
export const options = {
  stages: [
    { duration: '30s', target: 10 },   // Ramp up to 10 users
    { duration: '1m', target: 50 },    // Ramp up to 50 users
    { duration: '2m', target: 100 },   // Stay at 100 users
    { duration: '30s', target: 0 },    // Ramp down
  ],
  thresholds: {
    http_req_duration: ['p(95)<5000'],  // 95% of requests should be < 5s
    errors: ['rate<0.1'],               // Error rate < 10%
  },
};

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const API_KEY = __ENV.API_KEY || 'test-api-key';

const headers = {
  'Content-Type': 'application/json',
  'Authorization': `Bearer ${API_KEY}`,
};

// Test scenarios
export function chatCompletion() {
  const payload = JSON.stringify({
    model: 'gpt-3.5-turbo',
    messages: [
      { role: 'user', content: 'Hello, how are you?' },
    ],
    'x-gateway': {
      cache: true,
    },
  });

  const start = new Date();
  const response = http.post(`${BASE_URL}/v1/chat/completions`, payload, {
    headers,
    timeout: '30s',
  });
  const duration = new Date() - start;

  chatCompletionDuration.add(duration);

  const success = check(response, {
    'status is 200': (r) => r.status === 200,
    'response has choices': (r) => {
      try {
        const body = JSON.parse(r.body);
        return body.choices && body.choices.length > 0;
      } catch (e) {
        return false;
      }
    },
  });

  errorRate.add(!success);
  sleep(1);
}

export function healthCheck() {
  const response = http.get(`${BASE_URL}/health`);

  check(response, {
    'health check status is 200': (r) => r.status === 200,
    'health check returns healthy': (r) => {
      try {
        const body = JSON.parse(r.body);
        return body.status === 'healthy';
      } catch (e) {
        return false;
      }
    },
  });

  sleep(0.5);
}

export function listModels() {
  const response = http.get(`${BASE_URL}/v1/models`, { headers });

  check(response, {
    'list models status is 200': (r) => r.status === 200,
    'list models returns data': (r) => {
      try {
        const body = JSON.parse(r.body);
        return body.data && body.data.length > 0;
      } catch (e) {
        return false;
      }
    },
  });

  sleep(0.5);
}

export function getUsage() {
  const response = http.get(`${BASE_URL}/gateway/v1/usage`, { headers });

  check(response, {
    'get usage status is 200': (r) => r.status === 200,
  });

  sleep(0.5);
}

// Default function runs the chat completion test
export default function() {
  chatCompletion();
}

// Scenario-based testing
export function scenarios() {
  const scenario = Math.random();

  if (scenario < 0.7) {
    chatCompletion();
  } else if (scenario < 0.85) {
    listModels();
  } else if (scenario < 0.95) {
    getUsage();
  } else {
    healthCheck();
  }
}
