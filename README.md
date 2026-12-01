# LLM Gateway

A production-grade LLM API gateway that provides caching, rate limiting, fallbacks, cost tracking, and observability for AI applications.

## Features

### Implemented

- **Unified API** - OpenAI-compatible endpoints in front of OpenAI, Anthropic and Cohere, with request/response normalization and SSE streaming
- **Reliability** - Fallback routing between providers, retries with exponential backoff, circuit breaker, per-provider timeouts
- **Cost control** - Token counting with tiktoken, cost tracking, rate limiting, budget limits with an at-risk threshold
- **Caching** - Response cache in Redis
- **Gateway keys** - Each caller gets its own key, stored only as a SHA-256 digest in config. Unknown or missing keys get 401. Rate limits, budgets, logs and metrics see the client ID, never the key
- **Operations** - Prometheus metrics, a Grafana dashboard, health endpoints, usage analytics

### Not implemented yet

- **Load balancing across API keys** - Each provider takes a single key.
- **Published load-test results** - k6 scripts are in `tests/load/k6`; no measured numbers yet.

## Quick Start

### Prerequisites
- Go 1.22+
- Docker and Docker Compose (optional)
- Redis (for caching)

### Installation

```bash
# Clone the repository
git clone https://github.com/ishay60/llm-gateway.git
cd llm-gateway

# Copy config and set API keys
cp config.example.yaml config.yaml
# Edit config.yaml with your provider API keys

# Create a gateway key for each client and add its digest under clients: (the gateway won't start without one)
KEY=$(openssl rand -hex 32); echo "key: $KEY"
printf %s "$KEY" | shasum -a 256

# Build and run
make build
./bin/llm-gateway -config config.yaml

# Or use Docker Compose
docker-compose up -d
```

### Environment Variables

```bash
# Provider API Keys
export OPENAI_API_KEY="sk-..."
export ANTHROPIC_API_KEY="sk-ant-..."
export COHERE_API_KEY="..."

# Redis (optional, for caching)
export REDIS_ADDRESS="localhost:6379"

# Server
export GATEWAY_PORT=8080
export LOG_LEVEL=info
export LOG_FORMAT=json
```

## Usage

### Drop-in OpenAI Replacement

```python
import openai

# Point to gateway instead of OpenAI
client = openai.OpenAI(
    api_key="your-gateway-key",
    base_url="http://localhost:8080/v1"
)

# Use exactly like OpenAI
response = client.chat.completions.create(
    model="gpt-4",  # Gateway routes to best provider
    messages=[{"role": "user", "content": "Hello!"}],
)
```

### Use Different Providers

```python
# Use Anthropic
response = client.chat.completions.create(
    model="claude-3-opus",  # or "anthropic/claude-3-opus"
    messages=[{"role": "user", "content": "Hello!"}],
)

# Use Cohere
response = client.chat.completions.create(
    model="command-r",  # or "cohere/command-r"
    messages=[{"role": "user", "content": "Hello!"}],
)
```

### Enable Caching

```python
# Using header
response = client.chat.completions.create(
    model="gpt-4",
    messages=[{"role": "user", "content": "What is 2+2?"}],
    extra_headers={
        "X-Gateway-Cache": "true",
    }
)

# Using gateway options
response = client.chat.completions.create(
    model="gpt-4",
    messages=[{"role": "user", "content": "What is 2+2?"}],
    extra_body={
        "x-gateway": {
            "cache": True,
        }
    }
)
```

### Configure Fallbacks

```python
response = client.chat.completions.create(
    model="gpt-4",
    messages=[{"role": "user", "content": "Hello!"}],
    extra_body={
        "x-gateway": {
            "fallback": ["anthropic/claude-3-opus", "cohere/command-r"],
            "timeout_ms": 30000,
            "retry_count": 2,
        }
    }
)
```

## API Reference

### OpenAI-Compatible Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/v1/chat/completions` | POST | Chat completion |
| `/v1/models` | GET | List available models |

### Gateway-Specific Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/health` | GET | Gateway health |
| `/health/providers` | GET | Provider health status |
| `/metrics` | GET | Prometheus metrics |
| `/gateway/v1/usage` | GET | Usage statistics |
| `/gateway/v1/usage/costs` | GET | Cost breakdown |
| `/gateway/v1/requests` | GET | Request history |
| `/gateway/v1/providers` | GET | List providers |
| `/gateway/v1/limits` | GET | Rate limits |
| `/gateway/v1/cache/stats` | GET | Cache statistics |
| `/gateway/v1/cache/clear` | POST | Clear cache |
| `/gateway/v1/budget` | GET | Budget |

Every `/v1` and `/gateway/v1` endpoint needs `Authorization: Bearer <gateway key>`. Limits and budgets are set in config, not over HTTP, so a client cannot raise its own.

## Configuration

See `config.example.yaml` for full configuration options.

### Model Routing

```yaml
routing:
  default_provider: openai

  models:
    gpt-4:
      provider: openai
      fallback:
        - anthropic/claude-3-opus
      cost_per_1k_input: 0.03
      cost_per_1k_output: 0.06

    claude-3-opus:
      provider: anthropic
      fallback:
        - gpt-4
      cost_per_1k_input: 0.015
      cost_per_1k_output: 0.075

  fallback_triggers:
    status_codes: [429, 500, 502, 503]
    timeout: true
    error_contains: ["rate_limit", "overloaded"]
```

### Rate Limiting

```yaml
rate_limit:
  enabled: true
  requests_per_minute: 60
  tokens_per_minute: 100000
  burst_size: 10
```

### Budget Controls

```yaml
budget:
  enabled: true
  default_limit: 100.0  # $100
  alert_at: 0.8  # Alert at 80%
  limits:
    user-123: 500.0
    org-456: 1000.0
```

## Deployment

### Docker

```bash
# Build image
docker build -t llm-gateway .

# Run with Docker Compose
docker-compose up -d
```

### Kubernetes

```bash
# Apply Kubernetes manifests
kubectl apply -f deployments/kubernetes/

# Or use kubectl kustomize
kubectl apply -k deployments/kubernetes/
```

### Terraform (AWS)

```bash
cd deployments/terraform
terraform init
terraform plan
terraform apply
```

## Monitoring

### Prometheus Metrics

Key metrics exposed at `/metrics`:

- `llm_gateway_requests_total` - Total requests by provider, model, status
- `llm_gateway_request_duration_seconds` - Request latency
- `llm_gateway_tokens_total` - Token usage by type
- `llm_gateway_cost_dollars` - Cost tracking
- `llm_gateway_cache_hits_total` - Cache performance
- `llm_gateway_fallbacks_total` - Fallback events
- `llm_gateway_circuit_breaker_state` - Circuit breaker status

### Grafana Dashboard

Import the pre-built dashboard from `dashboards/grafana/llm-gateway.json`.

## Development

```bash
# Run tests
make test

# Run integration tests
make test-integration

# Run linter
make lint

# Build
make build

# Run locally
make run-dev
```

## Architecture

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

## License

MIT License - see LICENSE file for details.
