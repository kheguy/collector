package config

import (
	"flag"
	"fmt"
	"os"

	"github.com/caarlos0/env/v11"
)

// AgentConfig содержит настройки агента
// Интервалы задаются в секундах
type AgentConfig struct {
	Address        string `env:"ADDRESS"`
	ReportInterval int    `env:"REPORT_INTERVAL"`
	PollInterval   int    `env:"POLL_INTERVAL"`
	Key            string `env:"KEY"`
	CryptoKey      string `env:"CRYPTO_KEY"`
	RateLimit      int    `env:"RATE_LIMIT"`
}

// ServerConfig содержит настройки сервера
// StoreInterval задаётся в секундах
type ServerConfig struct {
	Address         string `env:"ADDRESS"`
	StoreInterval   int    `env:"STORE_INTERVAL"`
	FileStoragePath string `env:"FILE_STORAGE_PATH"`
	Restore         bool   `env:"RESTORE"`
	DBAddress       string `env:"DATABASE_DSN"`
	Key             string `env:"KEY"`
	CryptoKey       string `env:"CRYPTO_KEY"`
	AuditFile       string `env:"AUDIT_FILE"`
	AuditURL        string `env:"AUDIT_URL"`
}

// LoadAgent читает настройки агента из флагов и переменных окружения
// Переменные окружения имеют приоритет над флагами
func LoadAgent() (AgentConfig, error) {
	cfg := AgentConfig{
		Address:        "localhost:8080",
		ReportInterval: 10,
		PollInterval:   2,
		RateLimit:      1,
	}

	flags := flag.NewFlagSet("agent", flag.ContinueOnError)
	flags.StringVar(&cfg.Address, "a", cfg.Address, "Address of the server")
	flags.IntVar(&cfg.ReportInterval, "r", cfg.ReportInterval, "Report interval")
	flags.IntVar(&cfg.PollInterval, "p", cfg.PollInterval, "Poll interval")
	flags.StringVar(&cfg.Key, "k", cfg.Key, "Hash signing key")
	flags.StringVar(&cfg.CryptoKey, "crypto-key", cfg.CryptoKey, "Path to public key file")
	flags.IntVar(&cfg.RateLimit, "l", cfg.RateLimit, "Maximum number of concurrent requests")

	if err := flags.Parse(os.Args[1:]); err != nil {
		return AgentConfig{}, err
	}
	if err := env.Parse(&cfg); err != nil {
		return AgentConfig{}, err
	}
	if cfg.RateLimit < 1 {
		return AgentConfig{}, fmt.Errorf("rate limit must be at least 1, got %d", cfg.RateLimit)
	}
	return cfg, nil
}

// LoadServer читает настройки сервера из флагов и переменных окружения
// Переменные окружения имеют приоритет над флагами
func LoadServer() (ServerConfig, error) {
	cfg := ServerConfig{
		Address:         "localhost:8080",
		StoreInterval:   300,
		FileStoragePath: "/tmp/collector-metrics.json",
		Restore:         true,
		DBAddress:       "",
	}

	flags := flag.NewFlagSet("server", flag.ContinueOnError)
	flags.StringVar(&cfg.Address, "a", cfg.Address, "Address of the server")
	flags.IntVar(&cfg.StoreInterval, "i", cfg.StoreInterval, "Store interval")
	flags.StringVar(&cfg.FileStoragePath, "f", cfg.FileStoragePath, "File storage path")
	flags.BoolVar(&cfg.Restore, "r", cfg.Restore, "Restore metrics")
	flags.StringVar(&cfg.DBAddress, "d", cfg.DBAddress, "Database address")
	flags.StringVar(&cfg.Key, "k", cfg.Key, "Hash signing key")
	flags.StringVar(&cfg.CryptoKey, "crypto-key", cfg.CryptoKey, "Path to private key file")
	flags.StringVar(&cfg.AuditFile, "audit-file", cfg.AuditFile, "Audit log file path")
	flags.StringVar(&cfg.AuditURL, "audit-url", cfg.AuditURL, "Audit log receiver URL")

	if err := flags.Parse(os.Args[1:]); err != nil {
		return ServerConfig{}, err
	}
	if err := env.Parse(&cfg); err != nil {
		return ServerConfig{}, err
	}
	return cfg, nil
}
