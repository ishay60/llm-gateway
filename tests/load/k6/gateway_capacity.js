// Capacity / break-point test for the gateway against tests/load/fakeprovider.
// Run through tests/load/run.sh, never directly against a gateway configured with real providers.
//
// Open model: ramping-arrival-rate starts iterations at a target rate regardless of how slow the
// gateway gets (as long as VUs are available), so latency growth shows up instead of being hidden
// by fewer requests being sent. Option names checked against the k6 docs (see plan, "Docs checked").
//
// SKELETON: stage targets, thresholds and the summary format are TODO(ishay).

import http from 'k6/http';
import { check } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://127.0.0.1:8080';
const API_KEY = __ENV.API_KEY || 'loadtest-client-a';
const MODEL = __ENV.MODEL || 'gpt-4o-mini';
const STREAM = __ENV.STREAM === '1';
const RESULTS = __ENV.RESULTS || 'tests/load/results/latest.json';

if (!/^http:\/\/(127\.0\.0\.1|localhost)(:\d+)?$/.test(BASE_URL) && __ENV.ALLOW_REMOTE !== '1') {
  throw new Error(`refusing to load-test non-local BASE_URL ${BASE_URL}; set ALLOW_REMOTE=1 if you mean it`);
}

export const options = {
  discardResponseBodies: false,
  scenarios: {
    ramp: {
      executor: 'ramping-arrival-rate',
      startRate: 10,
      timeUnit: '1s',
      preAllocatedVUs: 50,
      maxVUs: 2000, // TODO(ishay): with 300-500ms fake latency, VUs needed ~ rate x latency; size it
      stages: [
        // TODO(ishay): choose steps. Hold each long enough for p99 to settle (>= 1m).
        { target: 50, duration: '1m' },
        { target: 100, duration: '1m' },
        { target: 200, duration: '1m' },
        { target: 400, duration: '1m' },
        { target: 800, duration: '1m' },
      ],
    },
  },
  thresholds: {
    // TODO(ishay): define the SLO that "broke" means, e.g. p99 < 2x fake latency, errors < 1%.
    // abortOnFail lets the run stop at the break point; decide if you want that.
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(99)<1500'],
  },
  summaryTrendStats: ['avg', 'min', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
};

const headers = {
  'Content-Type': 'application/json',
  Authorization: `Bearer ${API_KEY}`,
};

export default function () {
  const body = JSON.stringify({
    model: MODEL,
    stream: STREAM,
    max_tokens: 200,
    // Unique content so no cache can flatter the numbers.
    messages: [{ role: 'user', content: `summarize call ${__VU}-${__ITER}-${Date.now()}` }],
  });
  const res = http.post(`${BASE_URL}/v1/chat/completions`, body, {
    headers,
    timeout: '60s',
    tags: { stream: String(STREAM) },
  });
  check(res, {
    'status 200': (r) => r.status === 200,
    // TODO(ishay): separate checks per status class (429 from limiter vs 5xx vs timeout) so the
    // write-up can say exactly what failed first.
  });
}

// TODO(ishay): decide what goes in the published result (rate per stage, p50/p95/p99,
// error rate by status, dropped iterations). handleSummary returns { path: content }.
export function handleSummary(data) {
  return {
    [RESULTS]: JSON.stringify(data, null, 2),
    stdout: `\nwrote ${RESULTS}\n`,
  };
}
