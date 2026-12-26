package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.zerohttp.dev/zerohttp/v2/httpx"
	"go.zerohttp.dev/zerohttp/v2/zhtest"
)

const (
	cacheControl30  = httpx.CacheControlPublic + ", " + httpx.CacheControlMaxAge + "=30"
	cacheControl120 = httpx.CacheControlPublic + ", " + httpx.CacheControlMaxAge + "=120"

	signedURLSecret = "test-secret-0123456789abcdef012345"
)

const validConfig = `
[server]
bind_addr = "127.0.0.1:9099"
shutdown_timeout = "10s"

[otel]
enabled = true
service_name = "edge-file"
protocol = "http"
endpoint = "collector:4318"
export_interval = "15s"
insecure = true

[redis]
addr = "localhost:6380"
key_prefix = "test:"

[cache]
default_ttl = "30s"
max_object_bytes = 1024
key_prefix = "test-cache:"
lock_ttl = "15s"
cache_control = "public, max-age=30"
refresh_timeout = "10s"

[origin]
urls = ["http://localhost:8081", "http://localhost:8082"]
timeout = "5s"

[origin.health_check]
path = "/healthz"

[signed_urls]
enabled = true
secret = "` + signedURLSecret + `"

[admin]
addr = "127.0.0.1:9093"
token = "admin-token"
read_header_timeout = "2s"
read_timeout = "3s"
write_timeout = "4s"
idle_timeout = "5s"
max_body_bytes = 2048
purge_timeout = "6s"
`

func envName(key string) string {
	return strings.ToUpper(AppName) + "_" + key
}

// isolate runs the test in a temporary working directory and HOME, and clears
// environment variables that influence Load.
func isolate(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)

	for _, key := range []string{
		"CONFIG",
		"SERVER_BIND_ADDR", "SERVER_SHUTDOWN_TIMEOUT",
		"OTEL_ENABLED", "OTEL_SERVICE_NAME", "OTEL_PROTOCOL", "OTEL_ENDPOINT",
		"OTEL_EXPORT_INTERVAL", "OTEL_INSECURE",
		"REDIS_ADDR", "REDIS_USERNAME", "REDIS_PASSWORD", "REDIS_DB", "REDIS_KEY_PREFIX",
		"CACHE_DEFAULT_TTL", "CACHE_MAX_OBJECT_BYTES", "CACHE_KEY_PREFIX", "CACHE_LOCK_TTL",
		"CACHE_CACHE_CONTROL", "CACHE_CACHE_STATUS_HEADER", "CACHE_BYPASS_REQUEST_HEADERS", "CACHE_VARY",
		"CACHE_REFRESH_TIMEOUT",
		"ORIGIN_URLS", "ORIGIN_TIMEOUT", "ORIGIN_HEALTH_CHECK_INTERVAL",
		"ORIGIN_HEALTH_CHECK_TIMEOUT", "ORIGIN_HEALTH_CHECK_PATH",
		"SIGNED_URLS_ENABLED", "SIGNED_URLS_SECRET",
		"ADMIN_ADDR", "ADMIN_TOKEN", "ADMIN_READ_HEADER_TIMEOUT", "ADMIN_READ_TIMEOUT",
		"ADMIN_WRITE_TIMEOUT", "ADMIN_IDLE_TIMEOUT", "ADMIN_MAX_BODY_BYTES", "ADMIN_PURGE_TIMEOUT",
	} {
		t.Setenv(envName(key), "")
	}

	return dir
}

func withArgs(t *testing.T, flags ...string) {
	t.Helper()
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	os.Args = append([]string{AppName}, flags...)
}

func withConfigFile(t *testing.T, content string) {
	t.Helper()
	dir := isolate(t)
	zhtest.AssertNoError(t, os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o600))
}

func TestDefault(t *testing.T) {
	cfg := Default()

	zhtest.AssertEqual(t, ":8080", cfg.Server.BindAddr)
	zhtest.AssertEqual(t, 30*time.Second, cfg.Server.ShutdownTimeout)
	zhtest.AssertFalse(t, cfg.OTel.Enabled)
	zhtest.AssertEqual(t, AppName, cfg.OTel.ServiceName)
	zhtest.AssertEqual(t, "grpc", cfg.OTel.Protocol)
	zhtest.AssertEqual(t, "localhost:4317", cfg.OTel.Endpoint)
	zhtest.AssertEqual(t, 5*time.Second, cfg.OTel.ExportInterval)
	zhtest.AssertFalse(t, cfg.OTel.Insecure)
	zhtest.AssertEqual(t, "localhost:6379", cfg.Redis.Addr)
	zhtest.AssertEqual(t, "edge:", cfg.Redis.KeyPrefix)
	zhtest.AssertEqual(t, time.Minute, cfg.Cache.DefaultTTL)
	zhtest.AssertEqual(t, int64(10<<20), cfg.Cache.MaxObjectBytes)
	zhtest.AssertEqual(t, "cache:", cfg.Cache.KeyPrefix)
	zhtest.AssertEqual(t, 30*time.Second, cfg.Cache.LockTTL)
	zhtest.AssertEqual(t, "", cfg.Cache.CacheControl)
	zhtest.AssertEqual(t, 30*time.Second, cfg.Cache.RefreshTimeout)
	zhtest.AssertEqual(t, []string{httpx.HeaderAuthorization, httpx.HeaderCookie}, cfg.Cache.BypassRequestHeaders)
	zhtest.AssertEqual(t, []string{httpx.HeaderAcceptEncoding, httpx.HeaderAcceptLanguage}, cfg.Cache.Vary)
	zhtest.AssertEqual(t, []string{"http://localhost:8081"}, cfg.Origin.URLs)
	zhtest.AssertFalse(t, cfg.SignedURLs.Enabled)
	zhtest.AssertEqual(t, "", cfg.SignedURLs.Secret)
	zhtest.AssertEqual(t, "127.0.0.1:8082", cfg.Admin.Addr)
	zhtest.AssertEqual(t, "", cfg.Admin.Token)
	zhtest.AssertEqual(t, 5*time.Second, cfg.Admin.ReadHeaderTimeout)
	zhtest.AssertEqual(t, 10*time.Second, cfg.Admin.ReadTimeout)
	zhtest.AssertEqual(t, 10*time.Second, cfg.Admin.WriteTimeout)
	zhtest.AssertEqual(t, 60*time.Second, cfg.Admin.IdleTimeout)
	zhtest.AssertEqual(t, int64(1<<20), cfg.Admin.MaxBodyBytes)
	zhtest.AssertEqual(t, 5*time.Second, cfg.Admin.PurgeTimeout)
}

func TestApplyDefaultsFromEmptyConfig(t *testing.T) {
	cfg := &Config{}
	cfg.applyDefaults()

	zhtest.AssertEqual(t, ":8080", cfg.Server.BindAddr)
	zhtest.AssertEqual(t, 30*time.Second, cfg.Server.ShutdownTimeout)
	zhtest.AssertEqual(t, "localhost:6379", cfg.Redis.Addr)
	zhtest.AssertEqual(t, "edge:", cfg.Redis.KeyPrefix)
	zhtest.AssertEqual(t, time.Minute, cfg.Cache.DefaultTTL)
	zhtest.AssertEqual(t, int64(10<<20), cfg.Cache.MaxObjectBytes)
	zhtest.AssertEqual(t, "cache:", cfg.Cache.KeyPrefix)
	zhtest.AssertEqual(t, 30*time.Second, cfg.Cache.LockTTL)
	zhtest.AssertEqual(t, httpx.CacheControlPublic+", "+httpx.CacheControlMaxAge+"=60", cfg.Cache.CacheControl)
	zhtest.AssertEqual(t, "Cache-Status", cfg.Cache.CacheStatusHeader)
	zhtest.AssertEqual(t, []string{httpx.HeaderAuthorization, httpx.HeaderCookie}, cfg.Cache.BypassRequestHeaders)
	zhtest.AssertEqual(t, []string{httpx.HeaderAcceptEncoding, httpx.HeaderAcceptLanguage}, cfg.Cache.Vary)
	zhtest.AssertEqual(t, 30*time.Second, cfg.Cache.RefreshTimeout)
	zhtest.AssertEqual(t, []string{"http://localhost:8081"}, cfg.Origin.URLs)
	zhtest.AssertEqual(t, 10*time.Second, cfg.Origin.Timeout)
	zhtest.AssertEqual(t, 10*time.Second, cfg.Origin.HealthCheck.Interval)
	zhtest.AssertEqual(t, 2*time.Second, cfg.Origin.HealthCheck.Timeout)
	zhtest.AssertEqual(t, "/health", cfg.Origin.HealthCheck.Path)
	zhtest.AssertEqual(t, "127.0.0.1:8082", cfg.Admin.Addr)
	zhtest.AssertEqual(t, 5*time.Second, cfg.Admin.ReadHeaderTimeout)
	zhtest.AssertEqual(t, 10*time.Second, cfg.Admin.ReadTimeout)
	zhtest.AssertEqual(t, 10*time.Second, cfg.Admin.WriteTimeout)
	zhtest.AssertEqual(t, 60*time.Second, cfg.Admin.IdleTimeout)
	zhtest.AssertEqual(t, int64(1<<20), cfg.Admin.MaxBodyBytes)
	zhtest.AssertEqual(t, 5*time.Second, cfg.Admin.PurgeTimeout)
	zhtest.AssertEqual(t, AppName, cfg.OTel.ServiceName)
	zhtest.AssertEqual(t, "grpc", cfg.OTel.Protocol)
	zhtest.AssertEqual(t, "localhost:4317", cfg.OTel.Endpoint)
	zhtest.AssertEqual(t, 5*time.Second, cfg.OTel.ExportInterval)
}

func TestLoad_ConfigFile(t *testing.T) {
	withConfigFile(t, validConfig)
	withArgs(t)

	cfg, err := Load()
	zhtest.AssertNoError(t, err)

	zhtest.AssertEqual(t, "127.0.0.1:9099", cfg.Server.BindAddr)
	zhtest.AssertEqual(t, 10*time.Second, cfg.Server.ShutdownTimeout)
	zhtest.AssertTrue(t, cfg.OTel.Enabled)
	zhtest.AssertEqual(t, "edge-file", cfg.OTel.ServiceName)
	zhtest.AssertEqual(t, "http", cfg.OTel.Protocol)
	zhtest.AssertEqual(t, "collector:4318", cfg.OTel.Endpoint)
	zhtest.AssertEqual(t, 15*time.Second, cfg.OTel.ExportInterval)
	zhtest.AssertTrue(t, cfg.OTel.Insecure)
	zhtest.AssertEqual(t, "localhost:6380", cfg.Redis.Addr)
	zhtest.AssertEqual(t, "test:", cfg.Redis.KeyPrefix)
	zhtest.AssertEqual(t, 30*time.Second, cfg.Cache.DefaultTTL)
	zhtest.AssertEqual(t, int64(1024), cfg.Cache.MaxObjectBytes)
	zhtest.AssertEqual(t, "test-cache:", cfg.Cache.KeyPrefix)
	zhtest.AssertEqual(t, 15*time.Second, cfg.Cache.LockTTL)
	zhtest.AssertEqual(t, cacheControl30, cfg.Cache.CacheControl)
	zhtest.AssertEqual(t, 10*time.Second, cfg.Cache.RefreshTimeout)
	zhtest.AssertEqual(t, 2, len(cfg.Origin.URLs))
	zhtest.AssertEqual(t, 5*time.Second, cfg.Origin.Timeout)
	zhtest.AssertEqual(t, "/healthz", cfg.Origin.HealthCheck.Path)
	zhtest.AssertTrue(t, cfg.SignedURLs.Enabled)
	zhtest.AssertEqual(t, signedURLSecret, cfg.SignedURLs.Secret)
	zhtest.AssertEqual(t, "127.0.0.1:9093", cfg.Admin.Addr)
	zhtest.AssertEqual(t, "admin-token", cfg.Admin.Token)
	zhtest.AssertEqual(t, 2*time.Second, cfg.Admin.ReadHeaderTimeout)
	zhtest.AssertEqual(t, 3*time.Second, cfg.Admin.ReadTimeout)
	zhtest.AssertEqual(t, 4*time.Second, cfg.Admin.WriteTimeout)
	zhtest.AssertEqual(t, 5*time.Second, cfg.Admin.IdleTimeout)
	zhtest.AssertEqual(t, int64(2048), cfg.Admin.MaxBodyBytes)
	zhtest.AssertEqual(t, 6*time.Second, cfg.Admin.PurgeTimeout)

	// Untouched values keep their defaults.
	zhtest.AssertEqual(t, 10*time.Second, cfg.Origin.HealthCheck.Interval)
	zhtest.AssertEqual(t, 2*time.Second, cfg.Origin.HealthCheck.Timeout)
}

func TestLoad_FlagsOverrideFile(t *testing.T) {
	withConfigFile(t, validConfig)
	withArgs(t,
		"--bind-addr", "0.0.0.0:8080",
		"--otel-service-name", "edge-flag",
		"--otel-protocol", "grpc",
		"--otel-endpoint", "otel:4317",
		"--otel-export-interval", "20s",
		"--otel-insecure=false",
		"--redis-addr", "redis:6379",
		"--cache-default-ttl", "2m",
		"--cache-refresh-timeout", "5s",
		"--origin-url", "http://origin-a:8080,http://origin-b:8080",
	)

	cfg, err := Load()
	zhtest.AssertNoError(t, err)

	zhtest.AssertEqual(t, "0.0.0.0:8080", cfg.Server.BindAddr)
	zhtest.AssertEqual(t, "redis:6379", cfg.Redis.Addr)
	zhtest.AssertEqual(t, 2*time.Minute, cfg.Cache.DefaultTTL)
	zhtest.AssertEqual(t, 5*time.Second, cfg.Cache.RefreshTimeout)
	zhtest.AssertTrue(t, cfg.OTel.Enabled)
	zhtest.AssertEqual(t, "edge-flag", cfg.OTel.ServiceName)
	zhtest.AssertEqual(t, "grpc", cfg.OTel.Protocol)
	zhtest.AssertEqual(t, "otel:4317", cfg.OTel.Endpoint)
	zhtest.AssertEqual(t, 20*time.Second, cfg.OTel.ExportInterval)
	zhtest.AssertFalse(t, cfg.OTel.Insecure)
	zhtest.AssertEqual(t, []string{"http://origin-a:8080", "http://origin-b:8080"}, cfg.Origin.URLs)
}

func TestLoad_OriginURLsFromEnv(t *testing.T) {
	isolate(t)
	withArgs(t)
	t.Setenv(envName("ORIGIN_URLS"), "http://origin-a:8080, http://origin-b:8080")

	cfg, err := Load()
	zhtest.AssertNoError(t, err)
	zhtest.AssertEqual(t, []string{"http://origin-a:8080", "http://origin-b:8080"}, cfg.Origin.URLs)
}

func TestLoad_DerivesCacheControlFromTTL(t *testing.T) {
	isolate(t)
	withArgs(t, "--cache-default-ttl", "2m")

	cfg, err := Load()
	zhtest.AssertNoError(t, err)
	zhtest.AssertEqual(t, cacheControl120, cfg.Cache.CacheControl)
}

func TestLoad_EnvOverridesFile(t *testing.T) {
	withConfigFile(t, validConfig)
	withArgs(t)
	t.Setenv(envName("SERVER_BIND_ADDR"), "0.0.0.0:7777")
	t.Setenv(envName("OTEL_SERVICE_NAME"), "edge-env")
	t.Setenv(envName("OTEL_PROTOCOL"), "grpc")
	t.Setenv(envName("OTEL_ENDPOINT"), "collector-env:4317")
	t.Setenv(envName("OTEL_EXPORT_INTERVAL"), "10s")
	t.Setenv(envName("OTEL_INSECURE"), "false")
	t.Setenv(envName("REDIS_ADDR"), "redis-env:6379")
	t.Setenv(envName("ADMIN_TOKEN"), "env-token")

	cfg, err := Load()
	zhtest.AssertNoError(t, err)

	zhtest.AssertEqual(t, "0.0.0.0:7777", cfg.Server.BindAddr)
	zhtest.AssertEqual(t, "edge-env", cfg.OTel.ServiceName)
	zhtest.AssertEqual(t, "grpc", cfg.OTel.Protocol)
	zhtest.AssertEqual(t, "collector-env:4317", cfg.OTel.Endpoint)
	zhtest.AssertEqual(t, 10*time.Second, cfg.OTel.ExportInterval)
	zhtest.AssertFalse(t, cfg.OTel.Insecure)
	zhtest.AssertEqual(t, "redis-env:6379", cfg.Redis.Addr)
	zhtest.AssertEqual(t, "env-token", cfg.Admin.Token)
}

func TestLoad_HealthcheckSkipsValidation(t *testing.T) {
	isolate(t)
	withArgs(t, "--healthcheck")

	cfg, err := Load()
	zhtest.AssertNoError(t, err)
	zhtest.AssertTrue(t, cfg.Healthcheck)
	e := Default()
	zhtest.AssertEqual(t, e.Server.BindAddr, cfg.Server.BindAddr)
}

func TestLoad_InvalidOriginURL(t *testing.T) {
	withConfigFile(t, `
[origin]
urls = ["localhost:8081"]
`)
	withArgs(t)

	_, err := Load()
	zhtest.AssertError(t, err)
	zhtest.AssertErrorContains(t, err, "invalid URL")
}

func TestLoad_ExplicitConfigFile(t *testing.T) {
	dir := isolate(t)
	path := filepath.Join(dir, "edge.toml")
	zhtest.AssertNoError(t, os.WriteFile(path, []byte(validConfig), 0o600))
	withArgs(t, "--config", path)

	cfg, err := Load()
	zhtest.AssertNoError(t, err)
	zhtest.AssertEqual(t, "127.0.0.1:9099", cfg.Server.BindAddr)
}

func TestLoad_ConfigPathFromEnv(t *testing.T) {
	dir := isolate(t)
	path := filepath.Join(dir, "edge.toml")
	zhtest.AssertNoError(t, os.WriteFile(path, []byte(validConfig), 0o600))
	t.Setenv(envName("CONFIG"), path)
	withArgs(t)

	cfg, err := Load()
	zhtest.AssertNoError(t, err)
	zhtest.AssertEqual(t, "127.0.0.1:9099", cfg.Server.BindAddr)
}

func TestLoad_FileFromHomeConfig(t *testing.T) {
	dir := isolate(t)
	homeConfig := filepath.Join(dir, ".config", AppName)
	zhtest.AssertNoError(t, os.MkdirAll(homeConfig, 0o700))
	zhtest.AssertNoError(t, os.WriteFile(filepath.Join(homeConfig, "config.toml"), []byte(validConfig), 0o600))
	withArgs(t)

	cfg, err := Load()
	zhtest.AssertNoError(t, err)
	zhtest.AssertEqual(t, "127.0.0.1:9099", cfg.Server.BindAddr)
}

func TestLoad_Help(t *testing.T) {
	isolate(t)
	withArgs(t, "--help")

	_, err := Load()
	if !errors.Is(err, ErrHelp) {
		t.Fatalf("Load error = %v, want ErrHelp", err)
	}
}

func TestLoad_MissingExplicitFile(t *testing.T) {
	dir := isolate(t)
	withArgs(t, "--config", filepath.Join(dir, "missing.toml"))

	_, err := Load()
	zhtest.AssertErrorContains(t, err, "read config file")
}

func TestLoad_ShippedConfigFiles(t *testing.T) {
	for _, name := range []string{"config.example.toml", "config.docker.toml"} {
		path, err := filepath.Abs(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		t.Run(name, func(t *testing.T) {
			isolate(t)
			withArgs(t, "--config", path)

			cfg, err := Load()
			zhtest.AssertNoError(t, err)
			zhtest.AssertNotEmpty(t, cfg.Server.BindAddr)
		})
	}
}

func TestLoad_RejectsNonTOMLConfig(t *testing.T) {
	dir := isolate(t)
	path := filepath.Join(dir, "config.yaml")
	zhtest.AssertNoError(t, os.WriteFile(path, []byte("server:\n  bind_addr: :8080\n"), 0o600))
	withArgs(t, "--config", path)

	_, err := Load()
	zhtest.AssertErrorContains(t, err, ".toml")
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		errSub string
	}{
		{"valid", func(*Config) {}, ""},
		{"missing bind", func(c *Config) { c.Server.BindAddr = "" }, "bind_addr"},
		{"bad shutdown", func(c *Config) { c.Server.ShutdownTimeout = 0 }, "shutdown_timeout"},
		{"missing redis", func(c *Config) { c.Redis.Addr = "" }, "redis.addr"},
		{"bad ttl", func(c *Config) { c.Cache.DefaultTTL = 0 }, "default_ttl"},
		{"bad max object", func(c *Config) { c.Cache.MaxObjectBytes = 0 }, "max_object_bytes"},
		{"missing cache key prefix", func(c *Config) { c.Cache.KeyPrefix = "" }, "key_prefix"},
		{"bad lock ttl", func(c *Config) { c.Cache.LockTTL = 0 }, "lock_ttl"},
		{"bad refresh timeout", func(c *Config) { c.Cache.RefreshTimeout = 0 }, "refresh_timeout"},
		{"bad origin timeout", func(c *Config) { c.Origin.Timeout = 0 }, "origin.timeout"},
		{"bad origin url", func(c *Config) { c.Origin.URLs = []string{"localhost:8081"} }, "invalid URL"},
		{"signed urls without secret", func(c *Config) { c.SignedURLs.Enabled = true }, "signed_urls.secret"},
		{"signed urls short secret", func(c *Config) {
			c.SignedURLs.Enabled = true
			c.SignedURLs.Secret = "too-short"
		}, "at least 32 bytes"},
		{"signed urls valid secret", func(c *Config) {
			c.SignedURLs.Enabled = true
			c.SignedURLs.Secret = signedURLSecret
		}, ""},
		{"missing admin addr", func(c *Config) { c.Admin.Addr = "" }, "admin.addr"},
		{"bad admin timeout", func(c *Config) { c.Admin.IdleTimeout = 0 }, "admin timeouts"},
		{"bad admin max body", func(c *Config) { c.Admin.MaxBodyBytes = 0 }, "max_body_bytes"},
		{"bad admin purge timeout", func(c *Config) { c.Admin.PurgeTimeout = 0 }, "purge_timeout"},
		{"otel http protocol", func(c *Config) { c.OTel.Protocol = "http" }, ""},
		{"otel unsupported protocol", func(c *Config) { c.OTel.Protocol = "udp" }, "otel.protocol"},
		{"otel without endpoint", func(c *Config) { c.OTel.Enabled = true; c.OTel.Endpoint = "" }, "otel.endpoint"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Default()
			tt.mutate(cfg)
			err := cfg.Validate()
			if tt.errSub == "" {
				zhtest.AssertNoError(t, err)
				return
			}
			zhtest.AssertError(t, err)
			zhtest.AssertErrorContains(t, err, tt.errSub)
		})
	}
}
