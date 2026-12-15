package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"go.zerohttp.dev/zerohttp/v2/zhtest"

	"go.zerohttp.dev/example-edge-cache/internal/config"
)

func testRedis(t *testing.T) *redis.Client {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func testEdgeConfig(originURL string) *config.Config {
	cfg := config.Default()
	cfg.Server.BindAddr = "localhost:0"
	cfg.Metrics.Addr = "127.0.0.1:0"
	cfg.Origin.URLs = []string{originURL}
	cfg.Origin.HealthCheck.Path = "/health"
	cfg.Origin.HealthCheck.Timeout = time.Second
	return cfg
}

func healthyOrigin(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSetupTracerDisabled(t *testing.T) {
	tracerImpl, shutdown, err := setupTracer(&config.Config{})
	zhtest.AssertNoError(t, err)
	zhtest.AssertNil(t, tracerImpl)
	zhtest.AssertNotNil(t, shutdown)
	shutdown()
}

func TestSetupTracerInvalidConfig(t *testing.T) {
	cfg := config.Default()
	cfg.Tracer.Enabled = true
	cfg.Tracer.ServiceName = ""

	_, _, err := setupTracer(cfg)
	if err == nil {
		t.Fatal("expected configuration error")
	}
}

func TestSetupTracerEnabled(t *testing.T) {
	cfg := config.Default()
	cfg.Tracer.Enabled = true
	cfg.Tracer.Endpoint = "127.0.0.1:1"

	tracerImpl, shutdown, err := setupTracer(cfg)
	zhtest.AssertNoError(t, err)
	zhtest.AssertNotNil(t, tracerImpl)
	zhtest.AssertNotNil(t, shutdown)
	shutdown()
}

func TestSetupRedis(t *testing.T) {
	mr := miniredis.RunT(t)
	client, err := setupRedis(config.RedisConfig{Addr: mr.Addr()})
	zhtest.AssertNoError(t, err)
	zhtest.AssertNoError(t, client.Ping(context.Background()).Err())
	zhtest.AssertNoError(t, client.Close())
}

func TestSetupRedisFailure(t *testing.T) {
	_, err := setupRedis(config.RedisConfig{Addr: "127.0.0.1:1"})
	if err == nil {
		t.Fatal("expected connection error")
	}
}

func TestProxyConfigSingleTarget(t *testing.T) {
	cfg := proxyConfig(config.OriginConfig{URLs: []string{"http://origin:8080"}}, http.DefaultTransport)
	zhtest.AssertEqual(t, "http://origin:8080", cfg.Target)
	zhtest.AssertEqual(t, 0, len(cfg.Targets))
}

func TestProxyConfigMultipleTargets(t *testing.T) {
	cfg := proxyConfig(config.OriginConfig{
		URLs: []string{"http://origin-a:8080", "http://origin-b:8080"},
	}, http.DefaultTransport)

	zhtest.AssertEqual(t, 2, len(cfg.Targets))
	for _, backend := range cfg.Targets {
		zhtest.AssertEqual(t, 1, backend.Weight)
		zhtest.AssertNotNil(t, backend.Healthy)
		zhtest.AssertTrue(t, *backend.Healthy)
	}
}

func TestOriginHealthy(t *testing.T) {
	ctx := context.Background()
	healthCfg := config.HealthCheckConfig{Timeout: time.Second, Path: "/health"}

	healthy := healthyOrigin(t)
	zhtest.AssertTrue(t, originHealthy(ctx, healthy.URL, healthCfg))

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(failing.Close)
	zhtest.AssertFalse(t, originHealthy(ctx, failing.URL, healthCfg))

	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closed.URL
	closed.Close()
	zhtest.AssertFalse(t, originHealthy(ctx, closedURL, healthCfg))

	zhtest.AssertFalse(t, originHealthy(ctx, "://bad", healthCfg))
}

func TestReadinessHandler(t *testing.T) {
	client := testRedis(t)
	origin := healthyOrigin(t)
	cfg := testEdgeConfig(origin.URL)
	handler := readinessHandler(cfg, client)

	w := zhtest.Serve(handler, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/readyz", nil))
	zhtest.AssertWith(t, w).
		IsSuccess().
		JSONPathEqual("ready", true).
		JSONPathEqual("origin_healthy", 1).
		JSONPathEqual("origin_total", 1)
}

func TestReadinessHandlerOriginDown(t *testing.T) {
	client := testRedis(t)
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(failing.Close)

	handler := readinessHandler(testEdgeConfig(failing.URL), client)
	w := zhtest.Serve(handler, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/readyz", nil))
	zhtest.AssertWith(t, w).
		Status(http.StatusServiceUnavailable).
		JSONPathEqual("ready", false).
		JSONPathEqual("origin_healthy", 0)
}

func TestReadinessHandlerRedisDown(t *testing.T) {
	client := testRedis(t)
	origin := healthyOrigin(t)
	handler := readinessHandler(testEdgeConfig(origin.URL), client)
	zhtest.AssertNoError(t, client.Close())

	w := zhtest.Serve(handler, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/readyz", nil))
	zhtest.AssertWith(t, w).
		Status(http.StatusServiceUnavailable).
		JSONPathEqual("ready", false)
	zhtest.AssertTrue(t, strings.Contains(w.Body.String(), "redis"))
}

func TestProbe(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/livez" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	bindAddr := strings.TrimPrefix(server.URL, "http://")
	zhtest.AssertEqual(t, 0, probe(bindAddr))

	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(failing.Close)
	zhtest.AssertEqual(t, 1, probe(strings.TrimPrefix(failing.URL, "http://")))

	zhtest.AssertEqual(t, 1, probe("not-an-address"))
	zhtest.AssertEqual(t, 1, probe("127.0.0.1:1"))
}

func TestNewApp(t *testing.T) {
	client := testRedis(t)
	origin := healthyOrigin(t)
	cfg := testEdgeConfig(origin.URL)

	proxied := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Proxied", "true")
		_, _ = w.Write([]byte("proxied"))
	})
	app := newApp(cfg, proxied, client, nil)

	for _, path := range []string{"/livez", "/readyz", "/startupz"} {
		w := zhtest.Serve(app, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
		zhtest.AssertWith(t, w).IsSuccess()
	}

	w := zhtest.Serve(app, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/asset", nil))
	zhtest.AssertWith(t, w).
		IsSuccess().
		Body("proxied")
	zhtest.AssertEqual(t, "true", w.Header().Get("X-Proxied"))

	w = zhtest.Serve(app, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/asset", nil))
	zhtest.AssertWith(t, w).IsSuccess()
}

func TestRunTracerError(t *testing.T) {
	cfg := config.Default()
	cfg.Tracer.Enabled = true
	cfg.Tracer.ServiceName = ""

	if err := run(cfg); err == nil {
		t.Fatal("expected tracer configuration error")
	}
}

func TestRunRedisError(t *testing.T) {
	cfg := config.Default()
	cfg.Tracer.Enabled = false
	cfg.Redis.Addr = "127.0.0.1:1"

	if err := run(cfg); err == nil {
		t.Fatal("expected Redis connection error")
	}
}
