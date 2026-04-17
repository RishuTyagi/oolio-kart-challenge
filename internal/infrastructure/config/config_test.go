package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// ─── DSN ─────────────────────────────────────────────────────────────────────

func TestDatabaseConfig_DSN(t *testing.T) {
	tests := []struct {
		name string
		cfg  DatabaseConfig
		want string
	}{
		{
			name: "all fields populated",
			cfg: DatabaseConfig{
				Host: "db.example.com", Port: 5432,
				Name: "mydb", User: "admin", Password: "s3cr3t",
				MaxConns: 10, MinConns: 2,
			},
			want: "host=db.example.com port=5432 dbname=mydb user=admin password=s3cr3t sslmode=disable pool_max_conns=10 pool_min_conns=2",
		},
		{
			name: "zero conns included as-is",
			cfg: DatabaseConfig{
				Host: "localhost", Port: 5432,
				Name: "foodorder", User: "postgres", Password: "",
				MaxConns: 0, MinConns: 0,
			},
			want: "host=localhost port=5432 dbname=foodorder user=postgres password= sslmode=disable pool_max_conns=0 pool_min_conns=0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.cfg.DSN()
			if got != tt.want {
				t.Errorf("DSN:\n got  %q\n want %q", got, tt.want)
			}
		})
	}
}

// ─── setDefaults ─────────────────────────────────────────────────────────────

func TestSetDefaults_AppliesAllDefaults(t *testing.T) {
	cfg := &Config{}
	setDefaults(cfg)

	if cfg.Server.Port != 8080 {
		t.Errorf("Server.Port = %d, want 8080", cfg.Server.Port)
	}
	if cfg.Server.ReadTimeout != 10*time.Second {
		t.Errorf("ReadTimeout = %v, want 10s", cfg.Server.ReadTimeout)
	}
	if cfg.Server.WriteTimeout != 10*time.Second {
		t.Errorf("WriteTimeout = %v, want 10s", cfg.Server.WriteTimeout)
	}
	if cfg.Database.MaxConns != 20 {
		t.Errorf("Database.MaxConns = %d, want 20", cfg.Database.MaxConns)
	}
	if cfg.Database.MinConns != 2 {
		t.Errorf("Database.MinConns = %d, want 2", cfg.Database.MinConns)
	}
	if cfg.Coupon.MinLength != 8 {
		t.Errorf("Coupon.MinLength = %d, want 8", cfg.Coupon.MinLength)
	}
	if cfg.Coupon.MaxLength != 10 {
		t.Errorf("Coupon.MaxLength = %d, want 10", cfg.Coupon.MaxLength)
	}
	if cfg.Coupon.MinFiles != 2 {
		t.Errorf("Coupon.MinFiles = %d, want 2", cfg.Coupon.MinFiles)
	}
	if cfg.Coupon.StorePath != "data/coupons.db" {
		t.Errorf("Coupon.StorePath = %q, want data/coupons.db", cfg.Coupon.StorePath)
	}
	if cfg.Coupon.DefaultDiscount != 10 {
		t.Errorf("Coupon.DefaultDiscount = %v, want 10", cfg.Coupon.DefaultDiscount)
	}
}

func TestSetDefaults_DoesNotOverrideExisting(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{
			Port:         9090,
			ReadTimeout:  5 * time.Second,
			WriteTimeout: 5 * time.Second,
		},
		Database: DatabaseConfig{MaxConns: 50, MinConns: 5},
		Coupon: CouponConfig{
			MinLength:       6,
			MaxLength:       12,
			MinFiles:        3,
			StorePath:        "custom_key",
			DefaultDiscount: 20,
		},
	}
	setDefaults(cfg)

	if cfg.Server.Port != 9090 {
		t.Errorf("Server.Port = %d, want 9090 (should not be overridden)", cfg.Server.Port)
	}
	if cfg.Database.MaxConns != 50 {
		t.Errorf("MaxConns = %d, want 50 (should not be overridden)", cfg.Database.MaxConns)
	}
	if cfg.Coupon.MinLength != 6 {
		t.Errorf("MinLength = %d, want 6 (should not be overridden)", cfg.Coupon.MinLength)
	}
	if cfg.Coupon.StorePath != "custom_key" {
		t.Errorf("StorePath = %q, want custom_key (should not be overridden)", cfg.Coupon.StorePath)
	}
}

// ─── applyEnv ─────────────────────────────────────────────────────────────────

func setenv(t *testing.T, key, value string) {
	t.Helper()
	t.Setenv(key, value)
}

func TestApplyEnv_OverridesValues(t *testing.T) {
	setenv(t, "SERVER_PORT", "9999")
	setenv(t, "DB_HOST", "remote-db")
	setenv(t, "DB_PORT", "5433")
	setenv(t, "DB_NAME", "testdb")
	setenv(t, "DB_USER", "testuser")
	setenv(t, "DB_PASSWORD", "hunter2")
	setenv(t, "REDIS_ADDR", "redis:6380")
	setenv(t, "REDIS_PASSWORD", "redispass")
	setenv(t, "API_KEYS", "key1,key2,key3")

	cfg := &Config{}
	applyEnv(cfg)

	if cfg.Server.Port != 9999 {
		t.Errorf("Server.Port = %d, want 9999", cfg.Server.Port)
	}
	if cfg.Database.Host != "remote-db" {
		t.Errorf("Database.Host = %q, want remote-db", cfg.Database.Host)
	}
	if cfg.Database.Port != 5433 {
		t.Errorf("Database.Port = %d, want 5433", cfg.Database.Port)
	}
	if cfg.Database.Name != "testdb" {
		t.Errorf("Database.Name = %q, want testdb", cfg.Database.Name)
	}
	if cfg.Database.User != "testuser" {
		t.Errorf("Database.User = %q, want testuser", cfg.Database.User)
	}
	if cfg.Database.Password != "hunter2" {
		t.Errorf("Database.Password = %q, want hunter2", cfg.Database.Password)
	}
	if cfg.Redis.Addr != "redis:6380" {
		t.Errorf("Redis.Addr = %q, want redis:6380", cfg.Redis.Addr)
	}
	if cfg.Redis.Password != "redispass" {
		t.Errorf("Redis.Password = %q, want redispass", cfg.Redis.Password)
	}
	if len(cfg.Auth.APIKeys) != 3 || cfg.Auth.APIKeys[0] != "key1" || cfg.Auth.APIKeys[2] != "key3" {
		t.Errorf("Auth.APIKeys = %v, want [key1 key2 key3]", cfg.Auth.APIKeys)
	}
}

func TestApplyEnv_InvalidPortIgnored(t *testing.T) {
	setenv(t, "SERVER_PORT", "not-a-number")
	setenv(t, "DB_PORT", "also-not-a-number")

	cfg := &Config{
		Server:   ServerConfig{Port: 8080},
		Database: DatabaseConfig{Port: 5432},
	}
	applyEnv(cfg)

	if cfg.Server.Port != 8080 {
		t.Errorf("Server.Port = %d, should remain 8080 on parse failure", cfg.Server.Port)
	}
	if cfg.Database.Port != 5432 {
		t.Errorf("Database.Port = %d, should remain 5432 on parse failure", cfg.Database.Port)
	}
}

func TestApplyEnv_EmptyEnvVarsNoOp(t *testing.T) {
	for _, key := range []string{
		"SERVER_PORT", "DB_HOST", "DB_PORT", "DB_NAME",
		"DB_USER", "DB_PASSWORD", "REDIS_ADDR", "REDIS_PASSWORD", "API_KEYS",
	} {
		os.Unsetenv(key)
	}

	cfg := &Config{
		Server:   ServerConfig{Port: 1234},
		Database: DatabaseConfig{Host: "original-host"},
		Redis:    RedisConfig{Addr: "original:6379"},
	}
	applyEnv(cfg)

	if cfg.Server.Port != 1234 {
		t.Errorf("Server.Port changed without env var set")
	}
	if cfg.Database.Host != "original-host" {
		t.Errorf("Database.Host changed without env var set")
	}
}

// ─── Load ─────────────────────────────────────────────────────────────────────

func writeYAML(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad_ValidYAML(t *testing.T) {
	yaml := `
server:
  port: 8080
database:
  host: localhost
  port: 5432
  name: foodorder
  user: postgres
redis:
  addr: localhost:6379
coupon:
  min_length: 8
  max_length: 10
  min_files: 2
  store_path: data/coupons.db
  default_discount: 10
`
	path := writeYAML(t, t.TempDir(), yaml)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("Port = %d, want 8080", cfg.Server.Port)
	}
	if cfg.Database.Host != "localhost" {
		t.Errorf("Host = %q, want localhost", cfg.Database.Host)
	}
	if cfg.Coupon.DefaultDiscount != 10 {
		t.Errorf("DefaultDiscount = %v, want 10", cfg.Coupon.DefaultDiscount)
	}
}

func TestLoad_FileNotFound(t *testing.T) {
	_, err := Load("/nonexistent/path/config.yaml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoad_InvalidYAML(t *testing.T) {
	path := writeYAML(t, t.TempDir(), "server: [unclosed")
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestLoad_DefaultsAppliedWhenFieldsMissing(t *testing.T) {
	// Minimal YAML — all defaultable fields absent.
	path := writeYAML(t, t.TempDir(), "server:\n  port: 8080\n")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Coupon.MinLength != 8 {
		t.Errorf("Coupon.MinLength = %d, want default 8", cfg.Coupon.MinLength)
	}
	if cfg.Coupon.StorePath != "data/coupons.db" {
		t.Errorf("Coupon.StorePath = %q, want default data/coupons.db", cfg.Coupon.StorePath)
	}
}

func TestLoad_EnvOverridesYAML(t *testing.T) {
	yaml := "database:\n  host: yaml-host\n  port: 5432\n"
	path := writeYAML(t, t.TempDir(), yaml)

	t.Setenv("DB_HOST", "env-host")
	t.Setenv("DB_PASSWORD", "env-secret")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Database.Host != "env-host" {
		t.Errorf("Host = %q, want env-host (env should override YAML)", cfg.Database.Host)
	}
	if cfg.Database.Password != "env-secret" {
		t.Errorf("Password = %q, want env-secret", cfg.Database.Password)
	}
}
