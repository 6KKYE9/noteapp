package config

import (
	"os"
	"strconv"
	"sync"
	"time"
)

// 全局配置。生产部署时请通过环境变量覆盖，不要直接改这里的默认值。
type Config struct {
	AppName        string
	Version        string
	HTTPAddr       string
	DBPath         string
	JWTSecret      string
	JWTExpireHours int
	RunMode        string
	MaxPageSize    int
	DefaultPage    int
	DefaultSize    int
}

const (
	// 请替换为自己的密钥，切勿使用默认值上线
	defaultJWTSecret = "PLEASE_REPLACE_WITH_YOUR_OWN_SECRET"
	defaultAddr      = ":8080"
	defaultDBPath    = "note.db"
	defaultExpire    = 72
	defaultRunMode   = "debug"
)

var (
	cfg  *Config
	once sync.Once
)

// 读一次环境变量装进全局，后面各层直接拿，避免到处 os.Getenv
func Load() *Config {
	once.Do(func() {
		cfg = &Config{
			AppName:        "简易个人笔记后端管理系统软件",
			Version:        "V1.0",
			HTTPAddr:       env("NOTE_ADDR", defaultAddr),
			DBPath:         env("NOTE_DB", defaultDBPath),
			JWTSecret:      env("NOTE_JWT_SECRET", defaultJWTSecret),
			JWTExpireHours: envInt("NOTE_JWT_EXPIRE", defaultExpire),
			RunMode:        env("NOTE_MODE", defaultRunMode),
			MaxPageSize:    100,
			DefaultPage:    1,
			DefaultSize:    10,
		}
	})
	return cfg
}

func Get() *Config {
	if cfg == nil {
		return Load()
	}
	return cfg
}

// 密钥还是默认值就返回 true，启动时打条警告提醒替换
func (c *Config) UsingDefaultSecret() bool {
	return c.JWTSecret == defaultJWTSecret
}

func (c *Config) TokenTTL() time.Duration {
	return time.Duration(c.JWTExpireHours) * time.Hour
}

func (c *Config) FullName() string {
	return c.AppName + c.Version
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}
