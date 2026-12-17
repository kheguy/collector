package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/kheguy/collector/internal/agent"
	"github.com/kheguy/collector/internal/config"
	"github.com/kheguy/collector/internal/encryption"
	"github.com/kheguy/collector/internal/repository"
)

var buildVersion string = "N/A"
var buildDate string = "N/A"
var buildCommit string = "N/A"

func main() {
	fmt.Printf("Build version: %s\nBuild date: %s\nBuild commit: %s\n", buildVersion, buildDate, buildCommit)

	cfg, cfgErr := config.LoadAgent()

	if cfgErr != nil {
		log.Fatal("Config loading error: ", cfgErr)
	}

	publicKey, err := encryption.LoadPublicKey(cfg.CryptoKey)
	if err != nil {
		log.Fatal("Public key loading error: ", err)
	}

	storage := repository.NewMemoryStorage()

	addressWithProtocol := cfg.Address

	if !strings.Contains(addressWithProtocol, "http://") && !strings.Contains(addressWithProtocol, "https://") {
		addressWithProtocol = "http://" + addressWithProtocol
	}

	client := &http.Client{Timeout: 5 * time.Second}
	metricsAgent := agent.NewAgent(storage, addressWithProtocol, client, cfg.Key, publicKey)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	defer stop()

	if err := metricsAgent.Run(
		ctx,
		time.Duration(cfg.PollInterval),
		time.Duration(cfg.ReportInterval),
		cfg.RateLimit,
	); err != nil {
		path, saveErr := savePendingMetrics(storage)
		if saveErr != nil {
			log.Fatalf("Agent shutdown error: %v, unsent metrics save error: %v", err, saveErr)
		}
		if path != "" {
			log.Printf("Unsent metrics saved to %s", path)
		}
		log.Fatal("Agent shutdown error: ", err)
	}
}

func savePendingMetrics(storage *repository.MemoryStorage) (string, error) {
	metrics, err := storage.GetAll(context.Background())
	if err != nil {
		return "", err
	}
	if len(metrics) == 0 {
		return "", nil
	}
	file, err := os.CreateTemp("", "collector-agent-*.json")
	if err != nil {
		return "", err
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		return path, err
	}
	return path, repository.NewFileProcessor(path).Save(metrics)
}
