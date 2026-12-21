package platform

import (
	"os"
	"strconv"
	"time"
)

// Config 是后端运行配置，全部来自环境变量并提供开发默认值。
type Config struct {
	Addr        string
	DatabaseURL string
	JWTSecret   string
	TokenTTL    time.Duration
	UploadDir   string
}

// LoadConfig 读取环境变量；未设置时使用本机开发默认值。
func LoadConfig() Config {
	ttl := 12 * time.Hour
	if v := os.Getenv("MANCHA_TOKEN_TTL_HOURS"); v != "" {
		if h, err := strconv.Atoi(v); err == nil && h > 0 {
			ttl = time.Duration(h) * time.Hour
		}
	}
	cfg := Config{
		Addr:        envOr("MANCHA_ADDR", ":8080"),
		DatabaseURL: envOr("MANCHA_DATABASE_URL", "postgres://postgres@127.0.0.1:5432/mancha?sslmode=disable"),
		JWTSecret:   envOr("MANCHA_JWT_SECRET", "mancha-dev-secret-change-me"),
		TokenTTL:    ttl,
		UploadDir:   envOr("MANCHA_UPLOAD_DIR", "./uploads"),
	}
	return cfg
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
