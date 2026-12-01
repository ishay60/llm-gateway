# LLM Gateway: put it in front of real traffic

Goal: this gateway becomes the single entry point for every model call made by your services,
starting with summary-engine (Python/FastAPI). It closes the "infrastructure backend in Go,
behaviour under concurrency" gap that Telnyx (routing, retries, fallbacks, rate limits, per-team
keys, failure modes under concurrency), Wiz/ScaleOps (Go) and KO AI (cost control) ask about.

Done when: you can publish the load test: requests per second, latency percentiles, what broke
first, and how you fixed it.

Branch `scaffold/real-traffic` contains this plan, skeleton interfaces with TODOs, skipped tests
naming each guarantee, and a runnable load harness with a fake upstream. Core logic (keys,
budgets, rate limiter, retry/fallback) is yours to write.

---

## 1. Where the repo actually stands (read 2026-11-17)

### Build and test, as observed

| Check | Result on `main` (87f5b7a) | Result on this branch |
|---|---|---|
| `go build ./...` | **Fails.** `go.sum:130: wrong number of fields 4` (corrupted line). With that line removed, a fresh download fails `checksum mismatch` on `gin v1.9.1/go.mod`. Then two compile errors: `internal/server/routes.go:155` passes `err` where zap wants a `zap.Field`; `cmd/gateway/main.go:11` imports `time` unused. | Builds, `go vet` clean (see caveat). |
| `go test -race ./...` | Unit tests in analytics, config, providers, routing, tokenizer pass; `internal/server` and `cmd/gateway` fail to build. | All packages pass; new tests are skipped (`t.Skip("TODO: ...")`). |
| `go test -race -tags=integration ./tests/integration/...` | Not reached on main (build fails). After the compile fixes: **panics** `duplicate metrics collector registration attempted`, because `metrics.NewMetrics` registers on the global Prometheus registry and every test builds a new server. | Same panic. Fixing it is step 0. |
| Smoke: fakeprovider + gateway + curl | n/a | Non-streaming 200, streaming SSE works, 200 concurrent requests all 200 (`tests/load/fakeprovider`, `tests/load/config.loadtest.yaml`). |

Changes made on this branch to get there (commit "fix: make main build"):
- `go.sum`: removed the malformed line; replaced 8 hashes that did not match what Go computes from the
  GitHub source (beorn7/perks go.mod, go-spew, gin go.mod, go-playground/locales, leodido/go-urn
  go.mod, viper go.mod, testify, gotenv). 85 other github.com hashes matched.
- `routes.go:155` `err` -> `zap.Error(err)`; `main.go` drop unused `time` import.

Caveat, stated plainly: this sandbox blocks `proxy.golang.org`, `sum.golang.org` and the vanity
import hosts (`golang.org/x`, `go.uber.org`, `gopkg.in`, `google.golang.org`). I built in a scratch copy
using `replace` directives to the GitHub mirrors of those modules and `GOSUMDB=off`. So:
the corrected hashes were computed by Go from GitHub source but **not cross-checked against
sum.golang.org**, and the hashes for the vanity-path modules were **not checked at all**. On your
machine run `go mod verify && go build ./... && go test -race ./...` with the default GOPROXY/GOSUMDB;
Go will refuse any wrong hash. If it complains about a missing `gopkg.in/yaml.v3 v3.0.0-2020...` go.mod
entry, run `go mod tidy`.

### What exists and what it really does

| Area | Files | Real state |
|---|---|---|
| HTTP API, OpenAI-compatible | `internal/server/server.go`, `routes.go` | `/v1/chat/completions` (stream and non-stream), `/v1/models`, `/health`, `/metrics`, `/gateway/v1/*`. Works against the fake. |
| Auth | `server.go:authMiddleware` | **Any** bearer token is accepted and the raw token becomes the user ID. A caller can rotate random tokens to dodge limits. `PUT /gateway/v1/limits` and `PUT /gateway/v1/budget` let any caller raise their own limits. |
| Providers | `internal/providers/{openai,anthropic,cohere}.go` | Request/response mapping for 3 providers, SSE parsing. Timeout is `http.Client.Timeout`, which also covers reading the body, so it cuts long streams. `AnthropicProvider.Health` sends a real `/messages` request (costs money on every `/health/providers` call). OpenAI streams do not ask for usage. |
| Routing / fallback | `internal/routing/router.go` | Fallback chain from config or request. `tryProvider` computes `shouldFallback` and then returns `err` on both branches, so **every** error falls back, including 400s. `Route` mutates `req.Model`; after a successful fallback the cache stores under a different key than it read. |
| Retries | `internal/routing/retry.go`, `proxy.go:155` | Exponential backoff with jitter, but it wraps the whole `Route` (primary + all fallbacks): up to 4 x (1 + fallbacks) provider calls per request. No retry for streams. `GatewayOptions.TimeoutMS/RetryCount` and `providers.*.max_retries` are parsed and ignored. |
| Circuit breaker | `internal/routing/circuit_breaker.go` | Closed/open/half-open per provider. Half-open lets every concurrent request through (no single probe). 4xx and caller cancels count as failures. State gauge is never set. |
| Rate limit | `internal/ratelimit/limiter.go` | `golang.org/x/time/rate` per key, **in process** (N replicas = N x the limit, reset on restart). Request limit only; `AllowN` (tokens) is never called. `getLimiter` writes `lastAccess` without the lock (data race). Token bucket burst is `burst*1000`, so a request estimated above 10,000 tokens could never pass if it were wired. |
| Budget / cost | `internal/analytics/cost.go`, `tracker.go`, `proxy.go` | In-memory map, never reset, not shared. `CheckBudget` then `AddCost` is check-then-act: concurrent requests all pass the check. Cost is **added twice** per request (`proxy.go:187` and again in `tracker.Log`). Cached responses are charged. Streams are never charged. Prices come from hard-coded `config.DefaultModelConfigs()`, not your config (smoke test: `gpt-4o-mini` was priced at the unknown-model default). |
| Config | `internal/config/config.go` | Viper splits keys on `.`: loading `config.example.yaml` turns `gpt-3.5-turbo` into `gpt-3` with no provider (observed). Any dotted model name loses routing and price. |
| Cache | `internal/cache/cache.go` | Redis cache, falls back to `MemoryCache` if Redis is down. `MemoryCache` is a plain map with **no mutex**: concurrent requests will crash the process. Cache key has no client component (cross-client sharing). Hit/miss counters are non-atomic. |
| Metrics | `internal/metrics/prometheus.go` | Counters/histograms declared for requests, tokens, cost, cache, fallbacks, retries, breaker, provider latency, rate-limit hits. Only requests/tokens/cost/cache/rate-limit/provider-latency are recorded; fallbacks, retries, breaker state, active requests, provider errors, budget remaining are **never** recorded. `cost_dollars` and `rate_limit_hits_total` are labelled with the raw bearer token (secret in Prometheus, unbounded cardinality; observed in the smoke test). Streams are recorded with `provider="unknown"` and always `status="success"`. |
| Dashboard | `dashboards/grafana/llm-gateway.json` | Panels: request rate, error rate, latency p50/p95/p99 by provider, tokens, cost by provider, breaker state, fallbacks, rate-limit hits, cache hit rate. No cost-per-client panel; fallback and breaker panels would be empty (metrics never written). Not loaded into Grafana in this session. |
| Load tests | `tests/load/k6/load_test.js`, `stress_test.js` | Closed-model `stages` with `sleep`; go through the gateway to whatever provider is configured, i.e. **real paid APIs** with a normal config. No fake upstream. |
| Tokenizer | `pkg/tokenizer` | Exists, tested, not used by the gateway. |
| Deploy | `Dockerfile`, `docker-compose.yml` (gateway, redis, prometheus, grafana), `deployments/kubernetes`, `deployments/terraform` | Not exercised. Out of scope for this project; do not create cloud resources. |

---

## 2. Gap table

| Checklist item | State today | What closes it | Step |
|---|---|---|---|
| Per-client keys | Missing (any token accepted, raw token used as ID) | `internal/auth` KeyStore with hashed keys, client ID in context, admin-only limit/budget writes | 2 |
| Budgets per client | Present but wrong under concurrency, double-counted, in-memory, streams free | `internal/budget` reserve/commit/release in Redis via Lua | 4 |
| Rate limits per client | In-process request limit only | `internal/ratelimit/distributed.go` Redis token bucket for requests and tokens, 429 + Retry-After | 3 |
| Streaming responses | Works on the happy path | Disconnect cancels upstream, first-chunk-only fallback, idle timeout, TTFT metric, usage charged | 6 |
| Timeouts per provider | Only `http.Client.Timeout` (kills long streams) | Per-attempt `context.WithTimeout`, TTFB timeout for streams, total deadline | 5 |
| Retry and fallback rules per provider | Retries multiply over fallbacks; all errors fall back | `internal/routing/policy.go` Executor + Classify, bounded total attempts | 5 |
| Load test that pushes until something breaks | Scripts exist but would hit paid APIs | `tests/load/fakeprovider`, `config.loadtest.yaml`, `k6/gateway_capacity.js`, `run.sh` (runnable now) | 1, 8 |
| Dashboard: latency, error rate, cost per client, fallback rate | Latency + error rate exist; cost per client and fallback rate missing or empty | Client-ID labels, record fallbacks/retries, new panels | 7 |

---

## 3. Steps (in order; no dates)

Each step ends with the tests it un-skips passing under `-race`.

### Step 0 - Green baseline
- [ ] On your machine: `go mod verify`, `go build ./...`, `go test -race ./...` (see caveat above).
- [ ] `metrics.NewMetrics(ns, reg prometheus.Registerer)` using `promauto.With(reg)`; server takes the registry; `/metrics` serves that registry. (`promauto.With` and `prometheus.NewRegistry` exist in client_golang v1.18.0, checked in module source.)
- [ ] Integration tests pass: `go test -race -tags=integration ./tests/integration/...` (Redis: `redis-server` locally or the compose file).
- [ ] Fix the dotted-model-key bug (`internal/config/model_keys_test.go`): `viper.NewWithOptions(viper.KeyDelimiter("::"))` (exists in viper v1.18.2, checked in module source) or turn `models` into a list with a `name` field.
- [ ] CI (`.github/workflows/ci.yml`) green on the branch.

Done when: build, unit and integration tests pass locally and in CI, and `config.example.yaml` loads `gpt-3.5-turbo` intact.

### Step 1 - Baseline load run before fixing anything
Measure first, so "what broke first" is a real observation, not a story written afterwards.
- [ ] Install k6 (official install docs; record `k6 version` in the results).
- [ ] `tests/load/run.sh` (non-streaming) and `STREAM=1 tests/load/run.sh`, fake latency ~300 ms.
- [ ] `RACE=1 tests/load/run.sh`: gateway built with `-race`; save every race report.
- [ ] One run with Redis stopped and `cache.enabled: true` in a copy of the config (exercises the `MemoryCache` fallback).
- [ ] Record: max sustained RPS before the threshold fails, p50/p95/p99, error rate by status, CPU and memory of the gateway, first failure with log evidence.

Done when: `tests/load/results/run-*.json` exist for each run and you can say, with a log line or metric as evidence, what broke first.

### Step 2 - Per-client keys
Skeleton: `internal/auth/clients.go`, tests `internal/auth/clients_test.go`.
- [x] `HashKey`, `StaticKeyStore`, `Middleware`, `FromContext`; config section `clients:` with `key_sha256`.
- [x] Replace `server.authMiddleware`; every downstream use of `user_id` becomes `client.ID`.
- [x] `PUT /gateway/v1/limits` and `/budget`: admin key only, or remove. (Removed: limits and budgets come from config.)
- [x] Never log or label the raw key.
- [ ] Give summary-engine its own key; its OpenAI SDK call points `base_url` at the gateway.

Done when: unknown key -> 401, store error -> 503, `/metrics` shows `client_id="summary-engine"` and no key material, auth tests pass.

### Step 3 - Rate limits in Redis
Skeleton: `internal/ratelimit/distributed.go`, tests `distributed_test.go`.
- [ ] Lua script (decision D1), EVALSHA with NOSCRIPT reload.
- [ ] Two buckets per client: requests (cost 1) and tokens (cost = estimated prompt + max output tokens).
- [ ] 429 with `Retry-After`; metric `rate_limited_total{client_id, limit}`.
- [ ] Failure policy (decision D2) and a metric when it triggers.
- [ ] Load scenario: two gateway processes on one Redis, one client over its limit.

Done when: concurrent and two-instance tests pass (exactly Burst allowed, not 2x), and the two-instance load run shows the combined allowed rate equals the configured limit.

### Step 4 - Budgets that hold under concurrency
Skeleton: `internal/budget/budget.go`, tests `budget_test.go`.
- [ ] Reserve before routing, Commit with actual usage, Release on failure; Lua for Reserve and Commit.
- [ ] Micro-USD integers (decision D4); prices from your config, not `DefaultModelConfigs`.
- [ ] Remove the double `AddCost`; do not charge cache hits (or charge 0, and say so).
- [ ] Reservation TTL so a crashed instance does not hold money forever.
- [ ] 402 (current behaviour) or 429 for budget exceeded: pick one and document it for summary-engine.

Done when: 200 concurrent requests on a budget that fits 50 never commit more than the limit, one request is charged exactly once, budget tests pass.

### Step 5 - Timeouts, retries, fallbacks per provider
Skeleton: `internal/routing/policy.go`, tests `policy_test.go`.
- [ ] `Classify`, `Plan`, `Execute` (decision D5); per-attempt `context.WithTimeout`; copy the request per attempt.
- [ ] Retries live inside a step; fallback moves to the next step; `MaxTotalAttempts` and `TotalTimeout` cap everything.
- [ ] Circuit breaker: single half-open probe; only provider-side failures count.
- [ ] Record `retries_total`, `fallbacks_total`, breaker state.
- [ ] Make a second provider possible against the fake: an "openai-compatible" provider type that can be registered under any name, so `primary -> fallback` can both point at fakes (different ports and failure flags).
- [ ] Load scenario: primary fake with `-p5xx 0.2 -phang 0.02`, fallback fake healthy.

Done when: policy tests pass, and in that scenario the client-visible error rate stays under the SLO while `fallbacks_total` matches what the fake's `/stats` reports.

### Step 6 - Streaming under failure
Skeleton: `internal/routing/policy.go:ExecuteStream`, tests `internal/proxy/streaming_test.go`.
- [ ] Client disconnect cancels the upstream request (no goroutine leak; check with a goroutine count before/after).
- [ ] Fallback only before the first chunk (decision D6); after that, an SSE error event.
- [ ] TTFB timeout and idle timeout instead of `http.Client.Timeout` for streams.
- [ ] `server.write_timeout` vs long streams: extend per chunk with `http.ResponseController.SetWriteDeadline` (exists in Go 1.24 `net/http`, checked in stdlib source) or exempt the stream route.
- [ ] Usage at stream end: OpenAI `stream_options.include_usage` (not verified, see below), Anthropic `message_delta` usage (repo code reads it; not verified against docs). Charge the budget at the end.
- [ ] Metrics: real provider label, TTFT histogram, status reflects errors.

Done when: streaming tests pass and a 5-minute stream from the fake (`-chunks 3000 -chunk-delay 100ms`) completes through the gateway.

### Step 7 - Dashboard
- [ ] Panels: p50/p95/p99 latency (`histogram_quantile(0.99, sum by (le) (rate(llm_gateway_request_duration_seconds_bucket[5m])))`), error rate by status class, cost per client (`sum by (client_id) (increase(llm_gateway_cost_dollars[1h]))`), fallback rate (`sum(rate(llm_gateway_fallbacks_total[5m])) / sum(rate(llm_gateway_requests_total[5m]))`), plus rate-limited/s, in-flight, TTFT p95, breaker state.
- [ ] Bring up `docker compose up prometheus grafana redis` locally; point Prometheus at the gateway on the host.
- [ ] Screenshot during a load run for the write-up.

Done when: every panel shows data from a load run and the four required panels (latency, error rate, cost per client, fallback rate) are on the first row.

### Step 8 - Break it, fix it, publish
- [ ] Re-run step 1 scenarios on the finished gateway; raise the arrival rate until the threshold fails.
- [ ] Identify the first bottleneck with evidence (pprof CPU/heap/goroutine profile, Redis latency, logs). Candidates to check, not conclusions: per-request Info logging, Redis round trips per request (limiter + budget = at least 3), `http.Transport` connection pool limits to the upstream (`MaxIdleConnsPerHost`), JSON encode/decode, the `tracker.logs` slice (`logs[1:]` + append under one mutex).
- [ ] Fix one thing, re-run, compare.
- [ ] Write-up: setup (hardware, Go/k6 versions, fake latency), RPS at SLO, p50/p95/p99 per stage, what broke first, the fix, before/after numbers, dashboard screenshot.

Done when: the write-up is published (README section or blog post) with numbers from runs you can reproduce with `tests/load/run.sh`.

---

## 4. Decisions you need to make

Recommendations are labelled; the trade-off is the part to be able to say in an interview.

- **D1 Rate limit algorithm in Redis.** Token bucket (HASH tokens + last_refill, Lua) vs sliding window counter (two counters, weighted) vs fixed window (INCR + EXPIRE). Token bucket allows bursts up to capacity and handles variable cost (tokens per request) directly; sliding window counter is smoother at window edges and is what the Redis tutorial calls the best default; fixed window is simplest but allows up to 2x at the boundary. **Recommended: token bucket**, because LLM limits are weighted (tokens) and it matches the existing `x/time/rate` semantics.
- **D2 Redis down.** Fail-open (keep serving, local limiter) vs fail-closed (503). **Recommended: fail-open for rate limits, fail-closed for budgets** (availability vs money), each with a metric.
- **D3 Budget accounting.** Reserve-estimate-then-commit vs charge after the fact. Reserve/commit prevents concurrent overspend but over-reserves (max_tokens is a worst case) and can reject a request that would have fit. **Recommended: reserve/commit.**
- **D4 Money type.** int64 micro-USD vs float64 dollars. Integers make Redis `INCRBY` exact and avoid float drift across thousands of additions. **Recommended: int64 micro-USD.**
- **D5 Retry shape.** Retries inside each step + fallback + global caps vs one retrier around everything (today). **Recommended: inside each step**, max 2 attempts on 429/5xx/timeout, respect Retry-After, `MaxTotalAttempts` ~3, `TotalTimeout` below the caller's timeout (summary-engine's client timeout).
- **D6 Streaming retries.** Retry/fallback only before the first chunk vs buffer the whole response and retry anywhere. Buffering kills time-to-first-token. **Recommended: before first chunk only.**
- **D7 Key storage.** Hashed keys in config vs Redis/DB. A handful of internal clients does not need a DB. **Recommended: config now**, behind the `KeyStore` interface.
- **D8 Load tool.** k6 (repo already uses it; arrival-rate executors give an open model; JS) vs vegeta (Go CLI, constant rate) vs a Go program. **Chosen for the skeleton: k6.** Closed-model tests (fixed VUs with sleep, as in the old scripts) send fewer requests when the server slows down and hide latency; arrival-rate keeps the rate fixed.
- **D9 Per-client metrics.** `client_id` label (bounded, ~10 clients) vs per-client data only in logs. **Recommended: label**, never the key, never an unbounded value.
- **D10 What "broke" means.** Define the SLO in `gateway_capacity.js` thresholds before running (for example p99 < 2x fake latency and errors < 1%). Without it, "max RPS" is meaningless.

---

## 5. Interview questions each part prepares you for

Keys (step 2)
- Why hash API keys, and why SHA-256 is fine for random keys but not passwords?
- What should happen when the key store is unavailable: 401 or 503? Why?
- Why must the metric label be a client ID and not the key?

Rate limits (step 3)
- Token bucket vs sliding window vs fixed window in Redis: memory, accuracy, burst behaviour.
- Why Lua and not MULTI/EXEC or WATCH for a limiter?
- Two replicas, in-memory limiter: what is the effective limit? How do you prove the Redis one is exact?
- Whose clock do you use for refill, and what happens with skew between replicas?
- Fail-open or fail-closed when Redis is down?

Budgets (step 4)
- Explain the check-then-act race in `CheckBudget` + `AddCost` and how reserve/commit fixes it.
- Why integers for money? How do you make Commit idempotent?
- How do you charge a stream the client cancelled halfway?

Retries, fallbacks, timeouts (step 5)
- Why are retries around a fallback chain multiplicative, and what is a retry storm?
- Which errors do you retry, which fall back, which fail fast? Why not fall back on 400?
- Per-attempt timeout vs total deadline vs caller deadline: how do they compose with `context`?
- What does `http.Client.Timeout` cover, and why is it wrong for streams?
- Half-open circuit breaker under concurrency: why a single probe?

Streaming (step 6)
- How do retries and streaming interact? When is it too late to fall back?
- How does a client disconnect reach the upstream request in Go?
- Server WriteTimeout vs long SSE responses.
- How do you count tokens and cost for a stream?

Load test and "what breaks first" (steps 1, 8)
- Open vs closed load model; what goes wrong when the load generator slows down with the server?
- What broke first and how did you find it (pprof, race detector, metrics)?
- Why p99 and not average? How long must a stage run for p99 to mean something?
- What did the race detector find under load that unit tests did not?

Observability (step 7)
- How does `histogram_quantile` work and why must `le` stay in the `by` clause?
- Label cardinality: which labels did you refuse to add?

---

## 6. Files on this branch

| File | Kind |
|---|---|
| `docs/real-traffic-plan.md` | this plan |
| `internal/auth/clients.go`, `clients_test.go` | skeleton + skipped tests |
| `internal/budget/budget.go`, `budget_test.go` | skeleton + skipped tests |
| `internal/ratelimit/distributed.go`, `distributed_test.go` | skeleton + skipped tests |
| `internal/routing/policy.go`, `policy_test.go` | skeleton + skipped tests |
| `internal/proxy/streaming_test.go` | skipped tests |
| `internal/metrics/metrics_test.go` | skipped tests |
| `internal/cache/cache_test.go` | skipped tests (concurrency and tenant bugs found while reading) |
| `internal/config/model_keys_test.go` | skipped test documenting the observed dotted-key bug |
| `tests/load/fakeprovider/main.go` | complete fake OpenAI-compatible upstream (harness, not gateway logic) |
| `tests/load/config.loadtest.yaml` | gateway config pointing only at the fake |
| `tests/load/k6/gateway_capacity.js` | k6 skeleton, ramping-arrival-rate, local-only guard |
| `tests/load/run.sh` | starts fake + gateway + k6; refuses real provider hosts; unsets provider keys |

The old `tests/load/k6/load_test.js` and `stress_test.js` are unchanged. With a normal `config.yaml`
they call paid APIs; use `run.sh` instead.

---

## 7. Docs checked (opened 2026-11-17)

- k6 ramping-arrival-rate executor, docs labelled v2.4.x: https://grafana.com/docs/k6/latest/using-k6/scenarios/executors/ramping-arrival-rate/ (options `stages`, `preAllocatedVUs`, `startRate`, `timeUnit`, `maxVUs`; `discardResponseBodies` in the example).
- k6 custom summary (`handleSummary` returns `{path|stdout|stderr: string}`), docs labelled v2.4.x: https://grafana.com/docs/k6/latest/results-output/end-of-test/custom-summary/
- k6 releases: https://github.com/grafana/k6/releases (page showed v2.3.0 marked Latest, 21 Sep; v1.8.2, 12 Oct). The docs site says v2.4.x. Install the current release and record `k6 version`.
- Go `net/http` Client.Timeout ("includes connection time, any redirects, and reading the response body"; "will interrupt reading of the Response.Body"): https://go.dev/src/net/http/client.go?m=text
- Go 1.24.7 local stdlib source: `net/http/server.go` (Server.WriteTimeout), `net/http/responsecontroller.go` (`SetWriteDeadline`).
- Redis rate limiting tutorial (dated 2026-02-26): https://redis.io/tutorials/howtos/ratelimiting/ (all five algorithms use Lua via EVAL; why not MULTI/EXEC or WATCH; fixed window allows 2x at the boundary; sliding window counter recommended as default).
- Prometheus functions, `histogram_quantile` and the `le` label: https://prometheus.io/docs/prometheus/latest/querying/functions/
- Module sources in the Go module cache: client_golang v1.18.0 (`promauto.With`, `prometheus.NewRegistry`), golang.org/x/time v0.5.0 `rate` (token bucket doc; `WaitN` errors when n exceeds burst), viper v1.18.2 (`KeyDelimiter` option).

Could not open (blocked or not approved in this session): https://pkg.go.dev/net/http, https://redis.io/docs/latest/commands/incr/, https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create. https://developers.openai.com/api/docs/api-reference/chat opened but the part about `stream_options` was cut off.

## 8. Not verified

- OpenAI `stream_options.include_usage` and the shape of the final usage chunk. The fakeprovider imitates it; check the OpenAI API reference before relying on it.
- Anthropic streaming usage events (`message_start` / `message_delta` usage). Only seen in this repo's code.
- k6: the exact name and meaning of the dropped-iterations metric, `summaryTrendStats`, `abortOnFail`, `__VU`/`__ITER`/`__ENV`, and whether `--summary-export` is deprecated. The script uses `summaryTrendStats`, `__VU`, `__ITER`, `__ENV`; k6 itself is not installed here, so the script has **not been run**.
- Which k6 version is current (docs say v2.4.x, releases page showed v2.3.0 as Latest).
- `go.sum`: corrected hashes not cross-checked with sum.golang.org; vanity-path module hashes not checked at all (see section 1).
- Whether `go-redis/redis/v8` should move to `github.com/redis/go-redis/v9`. Not researched.
- Race-detector slowdown factor; do not compare `RACE=1` numbers with normal runs.
- Grafana dashboard JSON was not imported; Docker image tags in `docker-compose.yml` were not checked.
- Integration tests beyond the first panic (they stop at the duplicate-registration panic).
