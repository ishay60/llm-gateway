# LLM Gateway

A production-grade LLM API gateway that provides caching, rate limiting, fallbacks, cost tracking, and observability for AI applications.

## Features

### Phase 1: Foundation
- **Unified API** - Single API supporting OpenAI, Anthropic, and Cohere
- **Request/Response Normalization** - Consistent format across all providers
- **Streaming Support** - Full SSE streaming for all providers
- **API Key Management** - Per-user API key authentication
- **Request Logging** - Comprehensive request/response logging

### Phase 2: Reliability
- **Automatic Fallbacks** - If OpenAI fails, automatically try Anthropic
- **Retry with Exponential Backoff** - Smart retry logic with configurable backoff
- **Circuit Breaker Pattern** - Prevent cascade failures
- **Request Timeout Handling** - Configurable timeouts per provider
- **Load Balancing** - Distribute requests across API keys

### Phase 3: Cost Optimization
- **Token Counting** - Accurate token counting using tiktoken
- **Cost Tracking** - Real-time cost tracking per user/org
- **Rate Limiting** - Per-user/org request and token limits
- **Budget Alerts** - Alerts when approaching budget limits
- **Hard Budget Limits** - Prevent overspending

### Phase 4: Operations
- **Prometheus Metrics** - Comprehensive metrics for monitoring
- **Grafana Dashboards** - Pre-built dashboards for visualization
- **Health Endpoints** - Provider health monitoring
- **Request Analytics** - Usage statistics and cost breakdown

## Quick Start

### Prerequisites
- Go 1.22+
- Docker and Docker Compose (optional)
- Redis (for caching)

### Installation

```bash
# Clone the repository
git clone https://github.com/ishaymac/llm-gateway.git
cd llm-gateway

# Copy config and set API keys
cp config.example.yaml config.yaml
# Edit config.yaml with your API keys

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
| `/gateway/v1/limits` | GET/PUT | Rate limits |
| `/gateway/v1/cache/stats` | GET | Cache statistics |
| `/gateway/v1/cache/clear` | POST | Clear cache |
| `/gateway/v1/budget` | GET/PUT | Budget management |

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
