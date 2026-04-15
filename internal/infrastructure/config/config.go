package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Redis    RedisConfig    `yaml:"redis"`
	Auth     AuthConfig     `yaml:"auth"`
	Coupon   CouponConfig   `yaml:"coupon"`
}

type ServerConfig struct {
	Port         int           `yaml:"port"`
	ReadTimeout  time.Duration `yaml:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout"`
}

type DatabaseConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Name     string `yaml:"name"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	MaxConns int32  `yaml:"max_conns"`
	MinConns int32  `yaml:"min_conns"`
}

func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%d dbname=%s user=%s password=%s sslmode=disable pool_max_conns=%d pool_min_conns=%d",
		d.Host, d.Port, d.Name, d.User, d.Password, d.MaxConns, d.MinConns,
	)
}

type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type AuthConfig struct {
	APIKeys []string `yaml:"api_keys"`
}

type CouponConfig struct {
	LocalFiles      []string `yaml:"local_files"`
	MinLength       int      `yaml:"min_length"`
	MaxLength       int      `yaml:"max_length"`
	MinFiles        int      `yaml:"min_files"`
	RedisKey        string   `yaml:"redis_key"`
	Workers         int      `yaml:"workers"`
	MaxLinesPerSec  int      `yaml:"max_lines_per_sec"`  // 0 = unlimited; throttle CPU for background jobs
	DefaultDiscount float64  `yaml:"default_discount"`   // percentage discount applied to all valid coupons (e.g. 10 = 10%)
}

// Load reads config.yaml from the given path and applies environment variable
// overrides for sensitive fields.
func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open config: %w", err)
	}
	defer f.Close()

	var cfg Config
	if err := yaml.NewDecoder(f).Decode(&cfg); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}

	applyEnv(&cfg)
	setDefaults(&cfg)

	return &cfg, nil
}

// applyEnv overrides config values from environment variables.
// Convention: DB_HOST, DB_PASSWORD, REDIS_ADDR, API_KEYS (comma-separated), etc.
func applyEnv(cfg *Config) {
	if v := os.Getenv("SERVER_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.Server.Port = p
		}
	}
	if v := os.Getenv("DB_HOST"); v != "" {
		cfg.Database.Host = v
	}
	if v := os.Getenv("DB_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.Database.Port = p
		}
	}
	if v := os.Getenv("DB_NAME"); v != "" {
		cfg.Database.Name = v
	}
	if v := os.Getenv("DB_USER"); v != "" {
		cfg.Database.User = v
	}
	if v := os.Getenv("DB_PASSWORD"); v != "" {
		cfg.Database.Password = v
	}
	if v := os.Getenv("REDIS_ADDR"); v != "" {
		cfg.Redis.Addr = v
	}
	if v := os.Getenv("REDIS_PASSWORD"); v != "" {
		cfg.Redis.Password = v
	}
	if v := os.Getenv("API_KEYS"); v != "" {
		cfg.Auth.APIKeys = strings.Split(v, ",")
	}
}

func setDefaults(cfg *Config) {
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Server.ReadTimeout == 0 {
		cfg.Server.ReadTimeout = 10 * time.Second
	}
	if cfg.Server.WriteTimeout == 0 {
		cfg.Server.WriteTimeout = 10 * time.Second
	}
	if cfg.Database.MaxConns == 0 {
		cfg.Database.MaxConns = 20
	}
	if cfg.Database.MinConns == 0 {
		cfg.Database.MinConns = 2
	}
	if cfg.Coupon.MinLength == 0 {
		cfg.Coupon.MinLength = 8
	}
	if cfg.Coupon.MaxLength == 0 {
		cfg.Coupon.MaxLength = 10
	}
	if cfg.Coupon.MinFiles == 0 {
		cfg.Coupon.MinFiles = 2
	}
	if cfg.Coupon.RedisKey == "" {
		cfg.Coupon.RedisKey = "valid_coupons"
	}
	if cfg.Coupon.DefaultDiscount == 0 {
		cfg.Coupon.DefaultDiscount = 10
	}
}
