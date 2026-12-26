# zerohttp-example-edge-cache

[![CI](https://github.com/zerohttp-dev/example-edge-cache/actions/workflows/test.yaml/badge.svg)](https://github.com/zerohttp-dev/example-edge-cache/actions/workflows/test.yaml)
[![Coverage Status](https://coveralls.io/repos/github/zerohttp-dev/example-edge-cache/badge.svg?branch=master)](https://coveralls.io/github/zerohttp-dev/example-edge-cache?branch=master)

An HTTP edge cache example built with [zerohttp](https://github.com/zerohttp-dev/zerohttp). It is a caching reverse proxy backed by Redis whose policy comes from the origin's HTTP caching headers, not a static TTL.

## Features

### Freshness

- The origin drives the TTL: `s-maxage`, then `max-age`, then `Expires`/`Date`. `default_ttl` is only a fallback.
- `no-store` and `private` responses are never stored. `no-cache` responses are stored but revalidated before every use.
- `Age` follows RFC 9111, combining the origin's `Date`/`Age` with time spent in the cache.
- `only-if-cached` is answered from the cache or with `504 Gateway Timeout`.

### Revalidation and stale serving

- `If-None-Match` / `If-Modified-Since` are answered from the cache with `304 Not Modified`.
- Stale entries with validators are revalidated; a `304` refreshes the stored headers and age without refetching the body.
- `stale-while-revalidate` serves a stale response immediately and refreshes it in the background, coalescing concurrent refreshes.
- `stale-if-error` serves a stale response when the origin returns `5xx` or is unreachable.
- `must-revalidate` and `proxy-revalidate` disable stale serving.

### Cache keys and storage

- The cache key includes the origin's `Vary` fields and the configured `Vary` headers; `Vary: *` is never cached.
- Content-coded responses always vary by `Accept-Encoding`, even when the origin omits `Vary`. `Accept-Encoding` values are normalized so parameter order does not fragment the cache.
- Only heuristically cacheable statuses are stored. `302`/`307` require explicit freshness, and responses with `Set-Cookie` are never stored.
- Bodies over `max_object_bytes` and streaming responses pass through.
- Successful `POST`/`PUT`/`PATCH`/`DELETE` invalidate the target URI by deleting its metadata record; old variants expire on their own.

### Bypass

- Authenticated or cookie-carrying requests, request `Cache-Control: no-store`, `Range`, protocol upgrades, and methods other than `GET`/`HEAD`.

### Control plane

- `POST /purge` on the admin listener purges an absolute URL by deleting its metadata record, or every entry carrying a `Surrogate-Key` tag.
- Optional HMAC-signed URLs: `exp`/`sig` are validated at the edge and stripped before the origin. The core signer marks verified responses `Cache-Control: no-store`, so the edge cache does not store them and a shared cache cannot serve one after its signature expires.

### Operations

- Structured JSON logs with `trace_id` and `span_id` correlation.
- Optional OpenTelemetry logs, HTTP RED metrics, custom cache metrics, and traces over OTLP/gRPC or OTLP/HTTP, with `cache.status` span attributes and traced upstream requests.
- Readiness checks cover Redis and origin health.
- Distroless container image and Compose demo with Grafana LGTM.

`Cache-Status` (RFC 9211) reports the outcome:

```text
edge-cache; hit; ttl=60
edge-cache; fwd=miss; fwd-status=200; stored
edge-cache; fwd=bypass
edge-cache; fwd=stale; fwd-status=304
```

This is a deliberate RFC 9111 subset, not a full implementation: request `no-store` is a full bypass, stale responses carry no `Warning` header, and invalidation is best-effort across concurrent fetches. `Cache-Status` emits a single cache entry and strips upstream ones rather than appending to the multi-cache list described by RFC 9211.

## Architecture

```
client ──► edge (zerohttp)
              ├── signed URL validation (optional)
              ├── cache middleware (zerohttp): origin directives → Vary → Redis
              │     hit / fwd / stale outcomes
              ├── reverse proxy ──► origin pool (otelhttp when OTel is on)
              ├── OTLP logs, metrics, and traces
              └── /livez, /readyz, /startupz
operator ──► :8082/purge (bearer token)
```

Each URL has a small metadata record containing the origin's `Vary` list. Responses are stored under a key derived from the URL and the request's `Vary` header values. Invalidating a URL deletes the metadata record, which makes every variant unreachable. The tag index maps `Surrogate-Key` tags to stored keys for tag purges.

## Requirements

- Go 1.27+
- Redis 8+
- Docker and Compose v2 for `make redis`, `make compose-up`, `make integration`, and `make docker-build`

## Quick start

```shell
# terminal 1: Redis
docker run --rm -p 6379:6379 redis:8-alpine

# terminal 2: demo origin
go run ./cmd/origin --bind-addr :8081 --name origin

# terminal 3: edge
go run ./cmd/edge --config config.example.toml
```

The same steps are available as `make redis`, `make run-origin`, and `make run`.

```shell
curl -si localhost:8080/asset | grep -i cache-status      # fwd=miss
curl -si localhost:8080/asset | grep -i cache-status      # hit; ttl=…
curl -si localhost:8080/asset | grep -i age          # Age: 0

# Origin-driven freshness and stale serving
curl -si 'localhost:8080/asset?max-age=1&swr=60' | grep -i cache-status   # fwd=miss
sleep 2
curl -si 'localhost:8080/asset?max-age=1&swr=60' | grep -i cache-status   # hit; ttl=-…; detail=stale-while-revalidate

# Conditional requests (warm the entry first)
curl -s 'localhost:8080/asset?etag=1' > /dev/null
curl -si -H 'If-None-Match: "origin-v1"' 'localhost:8080/asset?etag=1' | head -1   # 304

# Bypass paths
curl -si 'localhost:8080/asset?no-store=1' | grep -i cache-status   # fwd=bypass (request no-store)
curl -si -H 'Authorization: Bearer t' localhost:8080/asset | grep -i cache-status  # fwd=bypass

curl -s localhost:8080/readyz
```

The demo origin shapes response headers with query parameters: `?max-age=30`, `?s-maxage=30`, `?no-store=1`, `?no-cache=1`, `?private=1`, `?must-revalidate=1`, `?swr=30`, `?sie=30`, `?age=30`, `?expires=30`, `?vary=Accept-Language`, `?etag=1`, `?last-modified=1`, `?tags=home,assets`, `?gzip=1`, `?set-cookie=1`, `?fail=1`, `?delay=200ms`.

## Purging

The admin listener starts only when a token is configured. Set a random token
in the environment; do not commit it or reuse the placeholder in
`config.example.toml`:

```shell
export EDGE_ADMIN_TOKEN="$(openssl rand -hex 32)"
go run ./cmd/edge --config config.example.toml
```

```shell
curl -s localhost:8080/asset > /dev/null
curl -s -X POST -H "Authorization: Bearer $EDGE_ADMIN_TOKEN" \
  localhost:8082/purge -d '{"url":"http://localhost:8080/asset"}'

curl -s 'localhost:8080/asset?tags=pages' > /dev/null
curl -s -X POST -H "Authorization: Bearer $EDGE_ADMIN_TOKEN" \
  localhost:8082/purge -d '{"tag":"pages"}'
```

The URL must be absolute and use the host:port clients use. URL purges delete the URL metadata record; tag purges delete the indexed variants directly.

## Signed URLs

```shell
SECRET="$(openssl rand -hex 32)"
EDGE_SIGNED_URLS_ENABLED=true EDGE_SIGNED_URLS_SECRET=$SECRET \
  go run ./cmd/edge --config config.example.toml

SIGNED=$(EDGE_SIGNING_SECRET=$SECRET go run ./cmd/sign --url 'http://localhost:8080/asset?etag=1')
curl -si "$SIGNED" | grep -i cache-status
```

The secret must be at least 32 bytes. Signatures bind the method, host, path, the query without `exp`/`sig`, and the expiry, using the core [`middleware/signedurl`](https://pkg.go.dev/go.zerohttp.dev/zerohttp/v2/middleware/signedurl) package. Verified signed responses carry `Cache-Control: no-store`, so the edge cache forwards each request to the origin instead of storing the response. This keeps a shared cache from serving a signed response after its signature expires.

## Observability

Logs are always written to stdout as JSON, with `trace_id` and `span_id` added when a request has an active span. When `otel.enabled` is true, the edge also exports:

- logs over OTLP/gRPC or OTLP/HTTP
- standard OpenTelemetry HTTP server metrics over OTLP/gRPC or OTLP/HTTP, including request duration, request and response body sizes, and active requests
- the cache custom metric `edge_cache_requests_total` with its `result` label, plus core cache middleware metrics
- traces over OTLP/gRPC or OTLP/HTTP

```shell
EDGE_OTEL_ENABLED=true EDGE_OTEL_ENDPOINT=localhost:4317 \
  EDGE_OTEL_INSECURE=true go run ./cmd/edge --config config.example.toml
```

Every request produces a server span, upstream requests are traced through `otelhttp`, and the cache outcome is recorded as the `cache.status` span attribute (`hit`, `miss`, `bypass`, `stale`, `revalidated`). Custom cache metrics flow through the OpenTelemetry registry adapter, so no Prometheus `/metrics` endpoint is exposed.

In the Compose stack, all three signals go to Grafana LGTM, which includes an OpenTelemetry Collector, Prometheus, Tempo, Loki, and Grafana. Open http://localhost:3000 to view the provisioned classic RED metrics dashboard and explore logs, traces, and custom `edge_cache_requests_total` metrics. The named `lgtm-data` volume persists telemetry under `/data`.

## Configuration

Configuration is TOML. The file is selected by `--config`, then `EDGE_CONFIG`, then a `config.toml` searched in `.`, `/etc/edge/`, and `$HOME/.config/edge`. Explicit paths require a `.toml` file. See [`config.example.toml`](config.example.toml).

| Key | Description | Default |
|---|---|---|
| `server.bind_addr` | HTTP listen address | `:8080` |
| `server.shutdown_timeout` | Graceful shutdown timeout | `30s` |
| `otel.enabled` | Enable OpenTelemetry logs, metrics, and traces | `false` |
| `otel.service_name` | OpenTelemetry service name | `edge` |
| `otel.protocol` | OTLP transport, `grpc` or `http` | `grpc` |
| `otel.endpoint` | OTLP collector address | `localhost:4317` |
| `otel.export_interval` | Batch export interval for logs, metrics, and traces | `5s` |
| `otel.insecure` | Disable TLS for the OTLP connection | `false` |
| `redis.addr` | Redis address | `localhost:6379` |
| `redis.key_prefix` | Redis key prefix | `edge:` |
| `cache.default_ttl` | Freshness when the origin sends no caching headers; also the revalidation horizon | `60s` |
| `cache.max_object_bytes` | Largest storable response | `10 MiB` |
| `cache.key_prefix` | Prefix for cache keys in Redis | `cache:` |
| `cache.lock_ttl` | TTL for distributed cache storage locks | `30s` |
| `cache.cache_control` | Fallback `Cache-Control` when the origin sends neither `Cache-Control` nor `Expires` | derived from `default_ttl` |
| `cache.cache_status_header` | RFC 9211 cache diagnostic header | `Cache-Status` |
| `cache.bypass_request_headers` | Request headers that bypass the cache | `Authorization`, `Cookie` |
| `cache.vary` | Request headers always included in the cache key | `Accept-Encoding`, `Accept-Language` |
| `cache.refresh_timeout` | Timeout for background refreshes | `30s` |
| `origin.urls` | Origin base URLs | `http://localhost:8081` |
| `origin.timeout` | Origin request timeout | `10s` |
| `origin.health_check.*` | Origin health probe interval/timeout/path | `10s` / `2s` / `/health` |
| `signed_urls.enabled` | Require HMAC-signed URLs | `false` |
| `signed_urls.secret` | HMAC-SHA256 secret, at least 32 bytes; load it from `EDGE_SIGNED_URLS_SECRET` or a secret manager, never commit it | none |
| `admin.addr` | Purge control plane listener; loopback by default | `127.0.0.1:8082` |
| `admin.token` | Bearer token (prefer `EDGE_ADMIN_TOKEN`); listener is disabled when empty | none |
| `admin.read_header_timeout` | Purge listener header read timeout | `5s` |
| `admin.read_timeout` | Purge listener request read timeout | `10s` |
| `admin.write_timeout` | Purge listener response write timeout | `10s` |
| `admin.idle_timeout` | Purge listener idle connection timeout | `60s` |
| `admin.max_body_bytes` | Largest purge request body | `1 MiB` |
| `admin.purge_timeout` | Timeout for purge Redis operations | `5s` |

Configuration priority: flags > `EDGE_*` environment variables > config file > defaults.

## Production settings

- Keep `admin.addr` on loopback. If an operator must reach the purge listener remotely, override the address explicitly and restrict access with network policy; never publish the purge listener to the internet.
- When exporting to a remote collector, leave `otel.insecure` false so TLS is verified. Use plaintext OTLP only for local or trusted collectors.
- Set `EDGE_ADMIN_TOKEN` and `EDGE_SIGNED_URLS_SECRET` from a secret manager or deployment configuration. The values in `config.example.toml` are placeholders, not credentials. Do not commit real secrets.
- The bundled configs serve plain HTTP. Terminate TLS in front of the edge or at the edge, and protect Redis with authentication and a private network.

## Docker

```shell
make compose-up
curl -s localhost:8080/asset
```

`make compose-down` stops the stack. Compose runs the edge, one demo origin, Redis, and Grafana LGTM. The edge serves clients on `:8080` and exports logs, metrics, and traces to `lgtm:4317`. Open http://localhost:3000 for Grafana. The purge listener binds to loopback inside the container and is not published by default; set `EDGE_ADMIN_ADDR=0.0.0.0:8082` and publish the port only on a trusted network. The purge listener starts when `EDGE_ADMIN_TOKEN` is set.

## Development

```shell
make test        # race tests
make integration # integration tests (requires Docker)
make lint        # golangci-lint
make fmt         # gofumpt + goimports
make audit       # govulncheck
make run         # run the edge with config.example.toml
```

## Notes

- Redis TTL expires entries; the middleware also checks the stored response's freshness and age so an in-memory or non-expiring store behaves correctly.
- This is not a full RFC 9111 implementation; the deviations are listed in [Features](#features).

## License

MIT License - see [LICENSE](LICENSE) for details.
