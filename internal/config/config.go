package config

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/caarlos0/env/v11"
)

// AgentConfig содержит настройки агента
// Во флагах и окружении интервалы задаются в секундах
type AgentConfig struct {
	Address        string   `env:"ADDRESS" json:"address"`
	ReportInterval interval `env:"REPORT_INTERVAL" json:"report_interval"`
	PollInterval   interval `env:"POLL_INTERVAL" json:"poll_interval"`
	Key            string   `env:"KEY" json:"key"`
	CryptoKey      string   `env:"CRYPTO_KEY" json:"crypto_key"`
	RateLimit      int      `env:"RATE_LIMIT" json:"rate_limit"`
}

// ServerConfig содержит настройки сервера
// Во флагах и окружении StoreInterval задаётся в секундах
type ServerConfig struct {
	Address         string   `env:"ADDRESS" json:"address"`
	StoreInterval   interval `env:"STORE_INTERVAL" json:"store_interval"`
	FileStoragePath string   `env:"FILE_STORAGE_PATH" json:"store_file"`
	Restore         bool     `env:"RESTORE" json:"restore"`
	DBAddress       string   `env:"DATABASE_DSN" json:"database_dsn"`
	Key             string   `env:"KEY" json:"key"`
	CryptoKey       string   `env:"CRYPTO_KEY" json:"crypto_key"`
	AuditFile       string   `env:"AUDIT_FILE" json:"audit_file"`
	AuditURL        string   `env:"AUDIT_URL" json:"audit_url"`
}

// LoadAgent читает настройки агента из JSON файла, флагов и окружения
// Окружение имеет приоритет над флагами, флаги над файлом
func LoadAgent() (AgentConfig, error) {
	cfg := AgentConfig{
		Address:        "localhost:8080",
		ReportInterval: interval(10 * time.Second),
		PollInterval:   interval(2 * time.Second),
		RateLimit:      1,
	}

	flags := flag.NewFlagSet("agent", flag.ContinueOnError)
	flags.StringVar(&cfg.Address, "a", cfg.Address, "Address of the server")
	flags.TextVar(&cfg.ReportInterval, "r", cfg.ReportInterval, "Report interval in seconds")
	flags.TextVar(&cfg.PollInterval, "p", cfg.PollInterval, "Poll interval in seconds")
	flags.StringVar(&cfg.Key, "k", cfg.Key, "Hash signing key")
	flags.StringVar(&cfg.CryptoKey, "crypto-key", cfg.CryptoKey, "Path to public key file")
	flags.IntVar(&cfg.RateLimit, "l", cfg.RateLimit, "Maximum number of concurrent requests")

	if err := loadConfig(flags, &cfg); err != nil {
		return AgentConfig{}, err
	}
	if err := env.Parse(&cfg); err != nil {
		return AgentConfig{}, err
	}
	if cfg.RateLimit < 1 {
		return AgentConfig{}, fmt.Errorf("rate limit must be at least 1, got %d", cfg.RateLimit)
	}
	if cfg.PollInterval <= 0 {
		return AgentConfig{}, fmt.Errorf("poll interval must be greater than zero, got %s", time.Duration(cfg.PollInterval))
	}
	if cfg.ReportInterval <= 0 {
		return AgentConfig{}, fmt.Errorf("report interval must be greater than zero, got %s", time.Duration(cfg.ReportInterval))
	}
	return cfg, nil
}

// LoadServer читает настройки сервера из JSON файла, флагов и окружения
// Окружение имеет приоритет над флагами, флаги над файлом
func LoadServer() (ServerConfig, error) {
	cfg := ServerConfig{
		Address:         "localhost:8080",
		StoreInterval:   interval(300 * time.Second),
		FileStoragePath: "/tmp/collector-metrics.json",
		Restore:         true,
		DBAddress:       "",
	}

	flags := flag.NewFlagSet("server", flag.ContinueOnError)
	flags.StringVar(&cfg.Address, "a", cfg.Address, "Address of the server")
	flags.TextVar(&cfg.StoreInterval, "i", cfg.StoreInterval, "Store interval in seconds")
	flags.StringVar(&cfg.FileStoragePath, "f", cfg.FileStoragePath, "File storage path")
	flags.BoolVar(&cfg.Restore, "r", cfg.Restore, "Restore metrics")
	flags.StringVar(&cfg.DBAddress, "d", cfg.DBAddress, "Database address")
	flags.StringVar(&cfg.Key, "k", cfg.Key, "Hash signing key")
	flags.StringVar(&cfg.CryptoKey, "crypto-key", cfg.CryptoKey, "Path to private key file")
	flags.StringVar(&cfg.AuditFile, "audit-file", cfg.AuditFile, "Audit log file path")
	flags.StringVar(&cfg.AuditURL, "audit-url", cfg.AuditURL, "Audit log receiver URL")

	if err := loadConfig(flags, &cfg); err != nil {
		return ServerConfig{}, err
	}
	if path := os.Getenv("STORE_FILE"); path != "" && os.Getenv("FILE_STORAGE_PATH") == "" {
		cfg.FileStoragePath = path
	}
	if err := env.Parse(&cfg); err != nil {
		return ServerConfig{}, err
	}
	return cfg, nil
}
