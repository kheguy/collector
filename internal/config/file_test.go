package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadAgentJSONConfig(t *testing.T) {
	clearConfigEnv(t)
	path := writeConfigFile(t, `{
		"address": "agent-file:8081",
		"report_interval": "500ms",
		"poll_interval": "1.5s",
		"key": "agent-secret",
		"crypto_key": "public.pem",
		"rate_limit": 3
	}`)
	t.Cleanup(replaceArgs("agent", "-c", path))

	cfg, err := LoadAgent()

	require.NoError(t, err)
	require.Equal(t, "agent-file:8081", cfg.Address)
	require.Equal(t, 500*time.Millisecond, time.Duration(cfg.ReportInterval))
	require.Equal(t, 1500*time.Millisecond, time.Duration(cfg.PollInterval))
	require.Equal(t, "agent-secret", cfg.Key)
	require.Equal(t, "public.pem", cfg.CryptoKey)
	require.Equal(t, 3, cfg.RateLimit)
}

func TestLoadServerJSONConfig(t *testing.T) {
	clearConfigEnv(t)
	path := writeConfigFile(t, `{
		"address": "server-file:8082",
		"store_interval": "500ms",
		"store_file": "metrics.json",
		"restore": false,
		"database_dsn": "postgres://localhost/metrics",
		"key": "server-secret",
		"crypto_key": "private.pem",
		"audit_file": "audit.jsonl",
		"audit_url": "http://localhost:8083/audit"
	}`)
	t.Cleanup(replaceArgs("server", "-config="+path))

	cfg, err := LoadServer()

	require.NoError(t, err)
	require.Equal(t, "server-file:8082", cfg.Address)
	require.Equal(t, 500*time.Millisecond, time.Duration(cfg.StoreInterval))
	require.Equal(t, "metrics.json", cfg.FileStoragePath)
	require.False(t, cfg.Restore)
	require.Equal(t, "postgres://localhost/metrics", cfg.DBAddress)
	require.Equal(t, "server-secret", cfg.Key)
	require.Equal(t, "private.pem", cfg.CryptoKey)
	require.Equal(t, "audit.jsonl", cfg.AuditFile)
	require.Equal(t, "http://localhost:8083/audit", cfg.AuditURL)
}

func TestLoadJSONConfigDefaultsAndZeroValues(t *testing.T) {
	t.Run("agent defaults", func(t *testing.T) {
		clearConfigEnv(t)
		t.Cleanup(replaceArgs("agent", "-c="+writeConfigFile(t, `{}`)))

		cfg, err := LoadAgent()

		require.NoError(t, err)
		require.Equal(t, "localhost:8080", cfg.Address)
		require.Equal(t, 10*time.Second, time.Duration(cfg.ReportInterval))
		require.Equal(t, 2*time.Second, time.Duration(cfg.PollInterval))
		require.Equal(t, 1, cfg.RateLimit)
	})
	t.Run("agent empty address", func(t *testing.T) {
		clearConfigEnv(t)
		t.Cleanup(replaceArgs("agent", "-c="+writeConfigFile(t, `{"address":""}`)))

		cfg, err := LoadAgent()

		require.NoError(t, err)
		require.Empty(t, cfg.Address)
		require.Equal(t, 10*time.Second, time.Duration(cfg.ReportInterval))
		require.Equal(t, 2*time.Second, time.Duration(cfg.PollInterval))
		require.Equal(t, 1, cfg.RateLimit)
	})
	t.Run("server defaults", func(t *testing.T) {
		clearConfigEnv(t)
		t.Cleanup(replaceArgs("server", "-c="+writeConfigFile(t, `{}`)))

		cfg, err := LoadServer()

		require.NoError(t, err)
		require.Equal(t, "localhost:8080", cfg.Address)
		require.Equal(t, 300*time.Second, time.Duration(cfg.StoreInterval))
		require.Equal(t, "/tmp/collector-metrics.json", cfg.FileStoragePath)
		require.True(t, cfg.Restore)
	})
	t.Run("server zero values", func(t *testing.T) {
		clearConfigEnv(t)
		path := writeConfigFile(t, `{"address":"","store_interval":"0s","store_file":"","restore":false}`)
		t.Cleanup(replaceArgs("server", "-c="+path))

		cfg, err := LoadServer()

		require.NoError(t, err)
		require.Empty(t, cfg.Address)
		require.Zero(t, time.Duration(cfg.StoreInterval))
		require.Empty(t, cfg.FileStoragePath)
		require.False(t, cfg.Restore)
	})
}

func TestLoadJSONConfigPriority(t *testing.T) {
	t.Run("agent", func(t *testing.T) {
		clearConfigEnv(t)
		path := writeConfigFile(t, `{
			"address":"file:8081","report_interval":"500ms","poll_interval":"3s",
			"key":"file-secret","crypto_key":"file-public.pem","rate_limit":2
		}`)
		t.Cleanup(replaceArgs("agent", "-c="+filepath.Join(t.TempDir(), "ignored.json"),
			"-a=flag:8083", "-r=4", "-p=2", "-k=", "-l=3"))
		t.Setenv("CONFIG", path)
		t.Setenv("ADDRESS", "env:8082")
		t.Setenv("REPORT_INTERVAL", "7")
		t.Setenv("RATE_LIMIT", "5")

		cfg, err := LoadAgent()

		require.NoError(t, err)
		require.Equal(t, "env:8082", cfg.Address)
		require.Equal(t, 7*time.Second, time.Duration(cfg.ReportInterval))
		require.Equal(t, 2*time.Second, time.Duration(cfg.PollInterval))
		require.Empty(t, cfg.Key)
		require.Equal(t, "file-public.pem", cfg.CryptoKey)
		require.Equal(t, 5, cfg.RateLimit)
	})
	t.Run("server", func(t *testing.T) {
		clearConfigEnv(t)
		path := writeConfigFile(t, `{
			"address":"file:8081","store_interval":"3s","store_file":"file.json","restore":true,
			"database_dsn":"file-dsn","key":"file-secret","audit_file":"file.jsonl"
		}`)
		t.Cleanup(replaceArgs("server", "-config="+filepath.Join(t.TempDir(), "ignored.json"),
			"-a=flag:8083", "-i=0", "-f=", "-r=false", "-d=flag-dsn", "-k=flag-secret", "-audit-file=flag.jsonl"))
		t.Setenv("CONFIG", path)
		t.Setenv("ADDRESS", "env:8082")
		t.Setenv("DATABASE_DSN", "env-dsn")
		t.Setenv("KEY", "env-secret")

		cfg, err := LoadServer()

		require.NoError(t, err)
		require.Equal(t, "env:8082", cfg.Address)
		require.Zero(t, time.Duration(cfg.StoreInterval))
		require.Empty(t, cfg.FileStoragePath)
		require.False(t, cfg.Restore)
		require.Equal(t, "env-dsn", cfg.DBAddress)
		require.Equal(t, "env-secret", cfg.Key)
		require.Equal(t, "flag.jsonl", cfg.AuditFile)

		t.Setenv("STORE_FILE", "env.json")
		cfg, err = LoadServer()
		require.NoError(t, err)
		require.Equal(t, "env.json", cfg.FileStoragePath)
		t.Setenv("FILE_STORAGE_PATH", "legacy.json")
		cfg, err = LoadServer()
		require.NoError(t, err)
		require.Equal(t, "legacy.json", cfg.FileStoragePath)
	})
}

func TestLoadJSONConfigErrors(t *testing.T) {
	tests := []struct {
		name    string
		command string
		body    string
	}{
		{name: "malformed JSON", command: "agent", body: `{`},
		{name: "invalid agent duration", command: "agent", body: `{"report_interval":"later"}`},
		{name: "invalid server duration", command: "server", body: `{"store_interval":"later"}`},
		{name: "zero rate limit", command: "agent", body: `{"rate_limit":0}`},
		{name: "zero agent interval", command: "agent", body: `{"report_interval":"0s"}`},
		{name: "missing file", command: "agent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			path := filepath.Join(t.TempDir(), "missing.json")
			if tt.body != "" {
				path = writeConfigFile(t, tt.body)
			}
			t.Cleanup(replaceArgs(tt.command, "-c="+path))
			if tt.command == "agent" {
				_, err := LoadAgent()
				require.Error(t, err)
			} else {
				_, err := LoadServer()
				require.Error(t, err)
			}
		})
	}
}

func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"CONFIG", "ADDRESS", "REPORT_INTERVAL", "POLL_INTERVAL", "KEY", "CRYPTO_KEY", "RATE_LIMIT",
		"STORE_INTERVAL", "STORE_FILE", "FILE_STORAGE_PATH", "RESTORE", "DATABASE_DSN", "AUDIT_FILE", "AUDIT_URL",
	} {
		t.Cleanup(unsetEnv(name))
	}
}

func writeConfigFile(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(data), 0600))
	return path
}
