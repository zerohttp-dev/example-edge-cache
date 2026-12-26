package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	zcconfig "go.zerohttp.dev/config/v2"
	"go.zerohttp.dev/zerohttp/v2/httpx"

	"go.zerohttp.dev/example-edge-cache/internal/edgecache"
)

// AppName is the application name. It drives the environment prefix and the
// config file search paths.
const AppName = "edge"

// ErrHelp is returned by Load when the user passes --help or -h.
var ErrHelp = zcconfig.ErrHelp

// Config is the edge cache configuration.
type Config struct {
	Server     ServerConfig    `mapstructure:"server"`
	OTel       OTelConfig      `mapstructure:"otel"`
	Redis      RedisConfig     `mapstructure:"redis"`
	Cache      CacheConfig     `mapstructure:"cache"`
	Origin     OriginConfig    `mapstructure:"origin"`
	SignedURLs SignedURLConfig `mapstructure:"signed_urls"`
	Admin      AdminConfig     `mapstructure:"admin"`
	// Healthcheck is set by the --healthcheck flag and is not read from the
	// config file.
	Healthcheck bool `mapstructure:"-"`
}

// OTelConfig holds OpenTelemetry export settings shared by logs, metrics,
// and traces.
type OTelConfig struct {
	Enabled        bool          `mapstructure:"enabled" flag:"otel-enabled" usage:"enable OpenTelemetry logs, metrics, and traces"`
	ServiceName    string        `mapstructure:"service_name" flag:"otel-service-name" usage:"OpenTelemetry service name"`
	Protocol       string        `mapstructure:"protocol" flag:"otel-protocol" usage:"OTLP protocol (grpc or http)"`
	Endpoint       string        `mapstructure:"endpoint" flag:"otel-endpoint" usage:"OTLP collector address"`
	ExportInterval time.Duration `mapstructure:"export_interval" flag:"otel-export-interval" usage:"telemetry export interval"`
	Insecure       bool          `mapstructure:"insecure" flag:"otel-insecure" usage:"disable TLS for OTLP"`
}

// SignedURLConfig configures HMAC-signed URL validation.
type SignedURLConfig struct {
	Enabled bool   `mapstructure:"enabled" flag:"signed-urls-enabled" usage:"Require HMAC-signed URLs"`
	Secret  string `mapstructure:"secret" flag:"-"`
}

// AdminConfig configures the purge control plane. When Token is empty the
// admin listener is not started.
type AdminConfig struct {
	Addr  string `mapstructure:"addr" flag:"admin-addr" usage:"Purge admin listen address (requires EDGE_ADMIN_TOKEN)"`
	Token string `mapstructure:"token" flag:"-"`

	// ReadHeaderTimeout, ReadTimeout, WriteTimeout, and IdleTimeout configure
	// the purge listener's HTTP server.
	ReadHeaderTimeout time.Duration `mapstructure:"read_header_timeout" flag:"-"`
	ReadTimeout       time.Duration `mapstructure:"read_timeout" flag:"-"`
	WriteTimeout      time.Duration `mapstructure:"write_timeout" flag:"-"`
	IdleTimeout       time.Duration `mapstructure:"idle_timeout" flag:"-"`

	// MaxBodyBytes caps the purge request body.
	MaxBodyBytes int64 `mapstructure:"max_body_bytes" flag:"-"`

	// PurgeTimeout bounds the Redis operations for a single purge request.
	PurgeTimeout time.Duration `mapstructure:"purge_timeout" flag:"-"`
}

// ServerConfig holds HTTP server configuration.
type ServerConfig struct {
	BindAddr        string        `mapstructure:"bind_addr" flag:"bind-addr" usage:"HTTP server address"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout" flag:"shutdown-timeout" usage:"Shutdown timeout"`
}

// RedisConfig holds Redis connection configuration.
type RedisConfig struct {
	Addr      string `mapstructure:"addr" flag:"redis-addr" usage:"Redis address"`
	Username  string `mapstructure:"username" flag:"redis-username" usage:"Redis username"`
	Password  string `mapstructure:"password" flag:"redis-password" usage:"Redis password"`
	DB        int    `mapstructure:"db" flag:"redis-db" usage:"Redis database number"`
	KeyPrefix string `mapstructure:"key_prefix" flag:"redis-key-prefix" usage:"Redis key prefix"`
}

// CacheConfig holds edge cache policy configuration.
type CacheConfig struct {
	DefaultTTL           time.Duration `mapstructure:"default_ttl" flag:"cache-default-ttl" usage:"Default cache TTL"`
	MaxObjectBytes       int64         `mapstructure:"max_object_bytes" flag:"-"`
	KeyPrefix            string        `mapstructure:"key_prefix" flag:"-" usage:"Cache key prefix in Redis"`
	LockTTL              time.Duration `mapstructure:"lock_ttl" flag:"cache-lock-ttl" usage:"Cache storage lock TTL"`
	CacheControl         string        `mapstructure:"cache_control" flag:"-"`
	CacheStatusHeader    string        `mapstructure:"cache_status_header" flag:"-"`
	BypassRequestHeaders []string      `mapstructure:"bypass_request_headers" flag:"-"`
	Vary                 []string      `mapstructure:"vary" flag:"-"`
	RefreshTimeout       time.Duration `mapstructure:"refresh_timeout" flag:"cache-refresh-timeout" usage:"Background refresh timeout"`
}

// OriginConfig holds the origin pool configuration.
type OriginConfig struct {
	URLs        []string          `mapstructure:"urls" flag:"-"`
	Timeout     time.Duration     `mapstructure:"timeout" flag:"-"`
	HealthCheck HealthCheckConfig `mapstructure:"health_check"`
}

// HealthCheckConfig configures origin health checking.
type HealthCheckConfig struct {
	Interval time.Duration `mapstructure:"interval" flag:"-"`
	Timeout  time.Duration `mapstructure:"timeout" flag:"-"`
	Path     string        `mapstructure:"path" flag:"-"`
}

const (
	defaultBindAddr          = ":8080"
	defaultShutdownTimeout   = 30 * time.Second
	defaultOTelProtocol      = "grpc"
	defaultOTelEndpoint      = "localhost:4317"
	defaultOTelInterval      = 5 * time.Second
	defaultRedisAddr         = "localhost:6379"
	defaultRedisKeyPrefix    = "edge:"
	defaultTTL               = time.Minute
	defaultMaxObjectBytes    = 10 << 20
	defaultCacheKeyPrefix    = "cache:"
	defaultLockTTL           = 30 * time.Second
	defaultCacheStatus       = edgecache.DefaultCacheStatusHeader
	defaultRefreshTimeout    = 30 * time.Second
	defaultOriginURL         = "http://localhost:8081"
	defaultOriginTimeout     = 10 * time.Second
	defaultHealthInterval    = 10 * time.Second
	defaultHealthTimeout     = 2 * time.Second
	defaultHealthPath        = "/health"
	defaultAdminAddr         = "127.0.0.1:8082"
	defaultAdminReadHeader   = 5 * time.Second
	defaultAdminReadTimeout  = 10 * time.Second
	defaultAdminWriteTimeout = 10 * time.Second
	defaultAdminIdleTimeout  = 60 * time.Second
	defaultAdminMaxBodyBytes = 1 << 20
	defaultAdminPurgeTimeout = 5 * time.Second
)

// Default returns the default configuration.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			BindAddr:        defaultBindAddr,
			ShutdownTimeout: defaultShutdownTimeout,
		},
		OTel: OTelConfig{
			ServiceName:    AppName,
			Protocol:       defaultOTelProtocol,
			Endpoint:       defaultOTelEndpoint,
			ExportInterval: defaultOTelInterval,
		},
		Redis: RedisConfig{
			Addr:      defaultRedisAddr,
			KeyPrefix: defaultRedisKeyPrefix,
		},
		Cache: CacheConfig{
			DefaultTTL:           defaultTTL,
			MaxObjectBytes:       defaultMaxObjectBytes,
			KeyPrefix:            defaultCacheKeyPrefix,
			LockTTL:              defaultLockTTL,
			CacheStatusHeader:    defaultCacheStatus,
			BypassRequestHeaders: []string{httpx.HeaderAuthorization, httpx.HeaderCookie},
			Vary:                 []string{httpx.HeaderAcceptEncoding, httpx.HeaderAcceptLanguage},
			RefreshTimeout:       defaultRefreshTimeout,
		},
		Origin: OriginConfig{
			URLs:    []string{defaultOriginURL},
			Timeout: defaultOriginTimeout,
			HealthCheck: HealthCheckConfig{
				Interval: defaultHealthInterval,
				Timeout:  defaultHealthTimeout,
				Path:     defaultHealthPath,
			},
		},
		Admin: AdminConfig{
			Addr:              defaultAdminAddr,
			ReadHeaderTimeout: defaultAdminReadHeader,
			ReadTimeout:       defaultAdminReadTimeout,
			WriteTimeout:      defaultAdminWriteTimeout,
			IdleTimeout:       defaultAdminIdleTimeout,
			MaxBodyBytes:      defaultAdminMaxBodyBytes,
			PurgeTimeout:      defaultAdminPurgeTimeout,
		},
	}
}

// Load reads configuration from CLI flags, environment variables, and an
// optional config file. Priority: flags > env > file > defaults.
//
// Environment variables use the EDGE_ prefix and the dotted config path with
// dots replaced by underscores, for example EDGE_SERVER_BIND_ADDR.
//
// The config file is selected by --config, then EDGE_CONFIG, then a
// config.toml found in ., /etc/edge/, or $HOME/.config/edge.
func Load() (*Config, error) {
	cfg := Default()

	// The shipped config files are public templates and are commonly copied or
	// mounted with mode 0644. Production services should keep the default
	// permission check and restrict their config file.
	loader := zcconfig.New(AppName, zcconfig.WithoutConfigFilePermissionCheck())
	if err := loader.Register(cfg); err != nil {
		return nil, fmt.Errorf("register config: %w", err)
	}
	if err := loader.BindSlice("origin-url", "origin.urls", cfg.Origin.URLs, "Origin URL (comma-separated for a pool)"); err != nil {
		return nil, fmt.Errorf("bind origin URLs: %w", err)
	}
	loader.FlagSet().Bool("healthcheck", false, "Check the local /livez endpoint and exit")

	if err := loader.Load(); err != nil {
		return nil, err
	}
	if err := loader.Unmarshal(cfg); err != nil {
		return nil, err
	}
	cfg.Healthcheck, _ = loader.FlagSet().GetBool("healthcheck")
	cfg.applyDefaults()

	if cfg.Healthcheck {
		return cfg, nil
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Server.BindAddr == "" {
		c.Server.BindAddr = defaultBindAddr
	}
	if c.Server.ShutdownTimeout <= 0 {
		c.Server.ShutdownTimeout = defaultShutdownTimeout
	}
	if c.Redis.Addr == "" {
		c.Redis.Addr = defaultRedisAddr
	}
	if c.Redis.KeyPrefix == "" {
		c.Redis.KeyPrefix = defaultRedisKeyPrefix
	}
	if c.Cache.DefaultTTL <= 0 {
		c.Cache.DefaultTTL = defaultTTL
	}
	if c.Cache.MaxObjectBytes <= 0 {
		c.Cache.MaxObjectBytes = defaultMaxObjectBytes
	}
	if c.Cache.KeyPrefix == "" {
		c.Cache.KeyPrefix = defaultCacheKeyPrefix
	}
	if c.Cache.LockTTL <= 0 {
		c.Cache.LockTTL = defaultLockTTL
	}
	if c.Cache.CacheControl == "" {
		c.Cache.CacheControl = fmt.Sprintf("%s, %s=%d",
			httpx.CacheControlPublic, httpx.CacheControlMaxAge, int64(c.Cache.DefaultTTL.Seconds()))
	}
	if c.Cache.CacheStatusHeader == "" {
		c.Cache.CacheStatusHeader = defaultCacheStatus
	}
	if c.Cache.RefreshTimeout <= 0 {
		c.Cache.RefreshTimeout = defaultRefreshTimeout
	}
	if len(c.Cache.BypassRequestHeaders) == 0 {
		c.Cache.BypassRequestHeaders = []string{httpx.HeaderAuthorization, httpx.HeaderCookie}
	}
	if len(c.Cache.Vary) == 0 {
		c.Cache.Vary = []string{httpx.HeaderAcceptEncoding, httpx.HeaderAcceptLanguage}
	}
	if len(c.Origin.URLs) == 0 {
		c.Origin.URLs = []string{defaultOriginURL}
	}
	if c.Origin.Timeout <= 0 {
		c.Origin.Timeout = defaultOriginTimeout
	}
	if c.Origin.HealthCheck.Interval <= 0 {
		c.Origin.HealthCheck.Interval = defaultHealthInterval
	}
	if c.Origin.HealthCheck.Timeout <= 0 {
		c.Origin.HealthCheck.Timeout = defaultHealthTimeout
	}
	if c.Origin.HealthCheck.Path == "" {
		c.Origin.HealthCheck.Path = defaultHealthPath
	}
	if c.Admin.Addr == "" {
		c.Admin.Addr = defaultAdminAddr
	}
	if c.Admin.ReadHeaderTimeout <= 0 {
		c.Admin.ReadHeaderTimeout = defaultAdminReadHeader
	}
	if c.Admin.ReadTimeout <= 0 {
		c.Admin.ReadTimeout = defaultAdminReadTimeout
	}
	if c.Admin.WriteTimeout <= 0 {
		c.Admin.WriteTimeout = defaultAdminWriteTimeout
	}
	if c.Admin.IdleTimeout <= 0 {
		c.Admin.IdleTimeout = defaultAdminIdleTimeout
	}
	if c.Admin.MaxBodyBytes <= 0 {
		c.Admin.MaxBodyBytes = defaultAdminMaxBodyBytes
	}
	if c.Admin.PurgeTimeout <= 0 {
		c.Admin.PurgeTimeout = defaultAdminPurgeTimeout
	}
	if c.OTel.ServiceName == "" {
		c.OTel.ServiceName = AppName
	}
	if c.OTel.Protocol == "" {
		c.OTel.Protocol = defaultOTelProtocol
	}
	if c.OTel.Endpoint == "" {
		c.OTel.Endpoint = defaultOTelEndpoint
	}
	if c.OTel.ExportInterval <= 0 {
		c.OTel.ExportInterval = defaultOTelInterval
	}
}

// Validate checks that the configuration is internally consistent.
func (c *Config) Validate() error {
	var errs []error

	if c.Server.BindAddr == "" {
		errs = append(errs, errors.New("server.bind_addr is required"))
	}
	if c.Server.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("server.shutdown_timeout must be positive"))
	}
	if c.Redis.Addr == "" {
		errs = append(errs, errors.New("redis.addr is required"))
	}
	if c.Cache.DefaultTTL <= 0 {
		errs = append(errs, errors.New("cache.default_ttl must be positive"))
	}
	if c.Cache.MaxObjectBytes <= 0 {
		errs = append(errs, errors.New("cache.max_object_bytes must be positive"))
	}
	if c.Cache.KeyPrefix == "" {
		errs = append(errs, errors.New("cache.key_prefix is required"))
	}
	if c.Cache.LockTTL <= 0 {
		errs = append(errs, errors.New("cache.lock_ttl must be positive"))
	}
	if c.Cache.RefreshTimeout <= 0 {
		errs = append(errs, errors.New("cache.refresh_timeout must be positive"))
	}

	if len(c.Origin.URLs) == 0 {
		errs = append(errs, errors.New("origin.urls must contain at least one URL"))
	}
	for _, rawURL := range c.Origin.URLs {
		u, err := url.Parse(rawURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, fmt.Errorf("origin.urls contains invalid URL %q", rawURL))
		}
	}
	if c.Origin.Timeout <= 0 {
		errs = append(errs, errors.New("origin.timeout must be positive"))
	}
	if c.Origin.HealthCheck.Interval <= 0 || c.Origin.HealthCheck.Timeout <= 0 {
		errs = append(errs, errors.New("origin.health_check interval and timeout must be positive"))
	}

	if c.SignedURLs.Enabled {
		switch {
		case strings.TrimSpace(c.SignedURLs.Secret) == "":
			errs = append(errs, errors.New("signed_urls.secret is required when signed_urls.enabled is true"))
		case len(c.SignedURLs.Secret) < 32:
			errs = append(errs, errors.New("signed_urls.secret must be at least 32 bytes"))
		}
	}
	if c.Admin.Addr == "" {
		errs = append(errs, errors.New("admin.addr is required"))
	}
	if c.Admin.ReadHeaderTimeout <= 0 || c.Admin.ReadTimeout <= 0 ||
		c.Admin.WriteTimeout <= 0 || c.Admin.IdleTimeout <= 0 {
		errs = append(errs, errors.New("admin timeouts must be positive"))
	}
	if c.Admin.MaxBodyBytes <= 0 {
		errs = append(errs, errors.New("admin.max_body_bytes must be positive"))
	}
	if c.Admin.PurgeTimeout <= 0 {
		errs = append(errs, errors.New("admin.purge_timeout must be positive"))
	}
	switch strings.ToLower(strings.TrimSpace(c.OTel.Protocol)) {
	case "", "grpc", "http":
	default:
		errs = append(errs, fmt.Errorf("otel.protocol %q is unsupported (use grpc or http)", c.OTel.Protocol))
	}
	if c.OTel.Enabled && c.OTel.Endpoint == "" {
		errs = append(errs, errors.New("otel.endpoint is required when otel.enabled is true"))
	}

	return errors.Join(errs...)
}
