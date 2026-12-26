package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.zerohttp.dev/zerohttp/v2/httpx"
	zhcache "go.zerohttp.dev/zerohttp/v2/middleware/cache"
	"go.zerohttp.dev/zerohttp/v2/zhtest"

	"go.zerohttp.dev/example-edge-cache/internal/config"
	"go.zerohttp.dev/example-edge-cache/internal/edgecache"
)

func TestNewAdminDisabled(t *testing.T) {
	if got := newAdmin(config.AdminConfig{}, testAdmin(t, edgecache.Config{})); got != nil {
		t.Fatalf("newAdmin = %v, want nil without a token", got)
	}
}

func TestAdminLifecycle(t *testing.T) {
	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	zhtest.AssertNoError(t, err)
	addr := lis.Addr().String()
	zhtest.AssertNoError(t, lis.Close())

	admin := newAdmin(testAdminConfig(addr), testAdmin(t, edgecache.Config{}))
	zhtest.AssertNotNil(t, admin)

	done := make(chan error, 1)
	go func() { done <- admin.Start() }()

	dialer := net.Dialer{Timeout: 50 * time.Millisecond}
	var conn net.Conn
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		conn, err = dialer.DialContext(context.Background(), "tcp", addr)
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	zhtest.AssertNoError(t, err)
	zhtest.AssertNoError(t, conn.Close())

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	zhtest.AssertNoError(t, admin.Shutdown(ctx))
	zhtest.AssertNoError(t, <-done)
}

func TestAdminStartError(t *testing.T) {
	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	zhtest.AssertNoError(t, err)
	defer func() { _ = lis.Close() }()

	admin := newAdmin(testAdminConfig(lis.Addr().String()), testAdmin(t, edgecache.Config{}))
	zhtest.AssertNotNil(t, admin)
	if err := admin.Start(); err == nil {
		t.Fatal("expected listen error")
	}
}

func TestAuthorized(t *testing.T) {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, purgePath, nil)
	zhtest.AssertFalse(t, authorized(req, "token"))

	req.Header.Set(httpx.HeaderAuthorization, httpx.AuthSchemeBearer+" wrong")
	zhtest.AssertFalse(t, authorized(req, "token"))

	req.Header.Set(httpx.HeaderAuthorization, httpx.AuthSchemeBearer+" token")
	zhtest.AssertTrue(t, authorized(req, "token"))
}

func testAdminConfig(addr string) config.AdminConfig {
	cfg := config.Default().Admin
	cfg.Addr = addr
	cfg.Token = "token"
	return cfg
}

func testAdmin(t *testing.T, cfg edgecache.Config) *edgecache.Middleware {
	t.Helper()
	if cfg.TTL <= 0 {
		cfg.TTL = time.Minute
	}
	if cfg.MaxObjectBytes <= 0 {
		cfg.MaxObjectBytes = 1 << 20
	}
	return edgecache.NewMiddleware(zhcache.NewMemoryStore(100), cfg)
}

func doPurge(t *testing.T, handler http.Handler, body string, withToken bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, purgePath, strings.NewReader(body))
	if withToken {
		req.Header.Set(httpx.HeaderAuthorization, httpx.AuthSchemeBearer+" token")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestPurgeHandlerAuth(t *testing.T) {
	handler := purgeHandler(testAdminConfig("127.0.0.1:0"), testAdmin(t, edgecache.Config{}))

	rec := doPurge(t, handler, `{"url":"http://edge.example/asset"}`, false)
	zhtest.AssertEqual(t, http.StatusUnauthorized, rec.Code)
}

func TestPurgeHandlerBadRequests(t *testing.T) {
	handler := purgeHandler(testAdminConfig("127.0.0.1:0"), testAdmin(t, edgecache.Config{}))

	tests := []struct {
		name string
		body string
	}{
		{"invalid json", `{`},
		{"unknown field", `{"path":"/asset"}`},
		{"neither", `{}`},
		{"both", `{"url":"http://edge.example/asset","tag":"group"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doPurge(t, handler, tt.body, true)
			zhtest.AssertEqual(t, http.StatusBadRequest, rec.Code)
		})
	}
}

func TestPurgeHandlerURL(t *testing.T) {
	handler := purgeHandler(testAdminConfig("127.0.0.1:0"), testAdmin(t, edgecache.Config{}))

	rec := doPurge(t, handler, `{"url":"http://edge.example/asset"}`, true)
	zhtest.AssertEqual(t, http.StatusOK, rec.Code)

	var response map[string]any
	zhtest.AssertNoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	zhtest.AssertEqual(t, "url", response["purged"])
	zhtest.AssertEqual(t, "http://edge.example/asset", response["url"])
}

func TestPurgeHandlerInvalidURL(t *testing.T) {
	handler := purgeHandler(testAdminConfig("127.0.0.1:0"), testAdmin(t, edgecache.Config{}))

	rec := doPurge(t, handler, `{"url":"not-a-url"}`, true)
	zhtest.AssertEqual(t, http.StatusBadRequest, rec.Code)
}

func TestPurgeHandlerMaxBodyBytes(t *testing.T) {
	adminCfg := testAdminConfig("127.0.0.1:0")
	adminCfg.MaxBodyBytes = 16
	handler := purgeHandler(adminCfg, testAdmin(t, edgecache.Config{}))

	rec := doPurge(t, handler, `{"url":"http://edge.example/asset"}`, true)
	zhtest.AssertEqual(t, http.StatusBadRequest, rec.Code)
}

func TestPurgeHandlerTag(t *testing.T) {
	t.Run("unconfigured", func(t *testing.T) {
		handler := purgeHandler(testAdminConfig("127.0.0.1:0"), testAdmin(t, edgecache.Config{}))
		rec := doPurge(t, handler, `{"tag":"group"}`, true)
		zhtest.AssertEqual(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("configured", func(t *testing.T) {
		handler := purgeHandler(testAdminConfig("127.0.0.1:0"), testAdmin(t, edgecache.Config{TagIndex: &noopTagIndex{}}))
		rec := doPurge(t, handler, `{"tag":"group"}`, true)
		zhtest.AssertEqual(t, http.StatusOK, rec.Code)

		var response map[string]any
		zhtest.AssertNoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		zhtest.AssertEqual(t, "tag", response["purged"])
		zhtest.AssertEqual(t, float64(0), response["keys"])
	})
}

type noopTagIndex struct{}

func (*noopTagIndex) Add(context.Context, string, []string, time.Duration) error { return nil }
func (*noopTagIndex) Keys(context.Context, string) ([]string, error)             { return nil, nil }
func (*noopTagIndex) Remove(context.Context, string) error                       { return nil }
