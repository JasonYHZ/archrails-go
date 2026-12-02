package application

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	// StorageModePostgres 使用 PostgreSQL + sqlc 持久化适配器。
	StorageModePostgres = "postgres"
	// StorageModeMemory 使用线程安全内存存储，仅用于本地演示或隔离测试。
	StorageModeMemory = "memory"
)

// Config 包含进程启动必需的引导配置。
type Config struct {
	HTTPAddr        string
	PostgresDSN     string
	StorageMode     string
	ShutdownTimeout time.Duration
	HealthTimeout   time.Duration
}

// LoadConfigFromEnv 从环境变量加载引导配置并提供安全默认值。
func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		HTTPAddr:        envOrDefault("APP_HTTP_ADDR", ":8080"),
		PostgresDSN:     envOrDefault("APP_PG_DSN", "postgres://postgres:postgres@127.0.0.1:5432/archrails_go?sslmode=disable"),
		StorageMode:     strings.ToLower(envOrDefault("APP_STORAGE_MODE", StorageModePostgres)),
		ShutdownTimeout: 10 * time.Second,
		HealthTimeout:   2 * time.Second,
	}

	if raw := strings.TrimSpace(os.Getenv("APP_SHUTDOWN_TIMEOUT")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			return Config{}, fmt.Errorf("invalid APP_SHUTDOWN_TIMEOUT %q", raw)
		}
		cfg.ShutdownTimeout = d
	}

	if cfg.StorageMode != StorageModePostgres && cfg.StorageMode != StorageModeMemory {
		return Config{}, fmt.Errorf("unsupported APP_STORAGE_MODE %q (expected postgres or memory)", cfg.StorageMode)
	}
	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
