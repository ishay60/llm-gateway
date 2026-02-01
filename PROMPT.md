# 🚀 llm-gateway - Production LLM Proxy & Gateway

## Project Goal
Build a production-grade LLM API gateway that provides caching, rate limiting, fallbacks, cost tracking, and observability for AI applications. Demonstrates AI infrastructure knowledge, backend mastery, and understanding of LLM operational concerns.

## Why This Project?
- Shows AI infrastructure expertise (not just using LLMs, but operating them)
- Demonstrates production engineering skills
- Highly practical - every company using LLMs needs this
- Combines backend mastery with AI domain knowledge

---

## Core Features to Implement

### Phase 1: Foundation
- [ ] Unified API supporting OpenAI, Anthropic, Cohere, etc.
- [ ] Request/response normalization across providers
- [ ] Basic proxying with streaming support
- [ ] API key management
- [ ] Request logging

### Phase 2: Reliability
- [ ] Automatic fallbacks (if OpenAI fails → Anthropic)
- [ ] Retry with exponential backoff
- [ ] Circuit breaker pattern
- [ ] Request timeout handling
- [ ] Load balancing across API keys

### Phase 3: Cost Optimization
- [ ] Semantic caching (cache similar prompts)
- [ ] Token counting and cost tracking
- [ ] Rate limiting per user/org
- [ ] Budget alerts and hard limits
- [ ] Prompt compression (optional)

### Phase 4: Operations
- [ ] Prometheus metrics & Grafana dashboards
- [ ] OpenTelemetry distributed tracing
- [ ] Request/response analytics
- [ ] A/B testing for prompts
- [ ] Admin dashboard

---

## Technical Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                        Clients                               │
│         (Your Apps using OpenAI SDK pointed at gateway)      │
└─────────────────────────┬───────────────────────────────────┘
                          │
┌─────────────────────────▼───────────────────────────────────┐
│                    LLM Gateway                               │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌──────────┐    │
│  │   Auth   │  │  Rate    │  │  Cache   │  │  Router  │    │
│  │  Layer   │  │ Limiter  │  │  Check   │  │          │    │
│  └────┬─────┘  └────┬─────┘  └────┬─────┘  └────┬─────┘    │
│       └─────────────┴─────────────┴─────────────┘          │
│                           │                                  │
│  ┌────────────────────────▼────────────────────────────┐   │
│  │              Request Processor                       │   │
│  │  - Token counting   - Logging   - Transforms        │   │
│  └────────────────────────┬────────────────────────────┘   │
└───────────────────────────┼─────────────────────────────────┘
                            │
       ┌────────────────────┼────────────────────┐
       │                    │                    │
       ▼                    ▼                    ▼
┌─────────────┐      ┌─────────────┐      ┌─────────────┐
│   OpenAI    │      │  Anthropic  │      │   Cohere    │
│     API     │      │     API     │      │     API     │
└─────────────┘      └─────────────┘      └─────────────┘
```

---

## Tech Stack Options

### Option A: Go (Recommended for learning)
```
Runtime: Go 1.22+
Framework: Gin or Echo
Cache: Redis + FAISS for semantic
Database: PostgreSQL
```

### Option B: Rust (Maximum performance)
```
Runtime: Tokio
Framework: Axum
Cache: Redis + Qdrant
Database: PostgreSQL (sqlx)
```

---

## API Design (OpenAI-Compatible)

### Chat Completions
```bash
# Works with existing OpenAI SDK!
POST /v1/chat/completions
Authorization: Bearer <gateway-api-key>

{
  "model": "gpt-4",        # or "anthropic/claude-3" or "auto"
  "messages": [...],
  "temperature": 0.7,
  "stream": true,

  # Gateway-specific options
  "x-gateway": {
    "cache": true,
    "fallback": ["anthropic/claude-3", "cohere/command"],
    "timeout_ms": 30000,
    "retry_count": 2
  }
}
```

### Gateway-Specific Endpoints
```
# Analytics
GET  /gateway/v1/usage              - Usage statistics
GET  /gateway/v1/usage/costs        - Cost breakdown
GET  /gateway/v1/requests           - Request history

# Configuration
GET  /gateway/v1/providers          - List configured providers
POST /gateway/v1/providers          - Add provider API key
GET  /gateway/v1/limits             - View rate limits
PUT  /gateway/v1/limits             - Update limits

# Cache
GET  /gateway/v1/cache/stats        - Cache hit/miss stats
POST /gateway/v1/cache/clear        - Clear cache

# Health
GET  /health                        - Gateway health
GET  /health/providers              - Provider health status
```

---

## Model Routing

```yaml
# config.yaml
routing:
  default_provider: openai

  models:
    gpt-4:
      provider: openai
      fallback: [anthropic/claude-3-opus]
      max_tokens: 8192
      cost_per_1k_input: 0.03
      cost_per_1k_output: 0.06

    gpt-3.5-turbo:
      provider: openai
      fallback: [anthropic/claude-3-haiku, cohere/command]
      cost_per_1k_input: 0.0005
      cost_per_1k_output: 0.0015

    auto:
      # Smart routing based on prompt complexity
      simple: gpt-3.5-turbo
      complex: gpt-4
      code: anthropic/claude-3-opus

  fallback_triggers:
    - status_code: [429, 500, 502, 503]
    - timeout: true
    - error_contains: ["rate_limit", "overloaded"]
```

---

## Semantic Cache Implementation

```go
// Cache similar prompts, not just exact matches

type SemanticCache struct {
    redis     *redis.Client
    embedder  EmbeddingService
    threshold float64  // Similarity threshold (e.g., 0.95)
}

func (c *SemanticCache) Get(prompt string) (*CachedResponse, error) {
    // 1. Generate embedding for prompt
    embedding := c.embedder.Embed(prompt)

    // 2. Search for similar cached prompts
    similar := c.searchSimilar(embedding, c.threshold)

    if similar != nil && similar.score > c.threshold {
        return c.redis.Get(similar.cacheKey)
    }

    return nil, ErrCacheMiss
}

func (c *SemanticCache) Set(prompt string, response Response) {
    embedding := c.embedder.Embed(prompt)
    key := generateCacheKey(embedding)

    c.storeEmbedding(key, embedding)
    c.redis.Set(key, response, TTL)
}
```

---

## Metrics to Track

```prometheus
# Request metrics
llm_gateway_requests_total{provider, model, status}
llm_gateway_request_duration_seconds{provider, model}
llm_gateway_tokens_total{provider, model, type=input|output}

# Cost metrics
llm_gateway_cost_dollars{provider, model, user}
llm_gateway_budget_remaining{user}

# Cache metrics
llm_gateway_cache_hits_total{type=exact|semantic}
llm_gateway_cache_misses_total
llm_gateway_cache_latency_seconds

# Reliability metrics
llm_gateway_fallbacks_total{from_provider, to_provider}
llm_gateway_retries_total{provider}
llm_gateway_circuit_breaker_state{provider}

# Provider health
llm_gateway_provider_latency_seconds{provider}
llm_gateway_provider_errors_total{provider, error_type}
```

---

## File Structure

```
llm-gateway/
├── go.mod (or Cargo.toml for Rust)
├── README.md
├── LICENSE
├── Makefile
├── Dockerfile
├── docker-compose.yml
├── config.example.yaml
├── .github/
│   └── workflows/
│       ├── ci.yml
│       ├── release.yml
│       └── docker.yml
├── cmd/
│   └── gateway/
│       └── main.go
├── internal/
│   ├── config/
│   │   └── config.go
│   ├── server/
│   │   ├── server.go
│   │   ├── routes.go
│   │   └── middleware.go
│   ├── proxy/
│   │   ├── proxy.go
│   │   ├── streaming.go
│   │   └── transform.go
│   ├── providers/
│   │   ├── provider.go
│   │   ├── openai.go
│   │   ├── anthropic.go
│   │   └── cohere.go
│   ├── cache/
│   │   ├── cache.go
│   │   ├── exact.go
│   │   └── semantic.go
│   ├── ratelimit/
│   │   ├── limiter.go
│   │   └── bucket.go
│   ├── routing/
│   │   ├── router.go
│   │   ├── fallback.go
│   │   └── loadbalancer.go
│   ├── analytics/
│   │   ├── tracker.go
│   │   ├── cost.go
│   │   └── usage.go
│   └── metrics/
│       └── prometheus.go
├── pkg/
│   └── tokenizer/
│       └── tiktoken.go
├── deployments/
│   ├── kubernetes/
│   │   ├── deployment.yaml
│   │   └── service.yaml
│   └── terraform/
├── dashboards/
│   └── grafana/
│       └── llm-gateway.json
└── tests/
    ├── integration/
    └── load/
        └── k6/
```

---

## Usage Examples

### Drop-in OpenAI Replacement
```python
import openai

# Point to gateway instead of OpenAI
client = openai.OpenAI(
    api_key="gateway-key-xxx",
    base_url="https://llm-gateway.example.com/v1"
)

# Use exactly like OpenAI
response = client.chat.completions.create(
    model="gpt-4",  # Gateway routes to best provider
    messages=[{"role": "user", "content": "Hello!"}],
    extra_headers={
        "X-Gateway-Cache": "true",
        "X-Gateway-Budget-ID": "project-123"
    }
)
```

### Auto Model Selection
```python
# Let gateway pick the best model
response = client.chat.completions.create(
    model="auto",  # Gateway analyzes prompt complexity
    messages=[...],
)
```

---

## Success Criteria

This project is complete when:
1. Works as drop-in replacement for OpenAI SDK
2. Semantic cache achieves >30% hit rate on typical workloads
3. Automatic fallback works transparently
4. Cost tracking accurate within 1%
5. Handles 1000+ req/sec with <50ms overhead
6. Has working Grafana dashboard
7. Kubernetes-ready with Helm chart
