package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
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

	metricsAgent := agent.NewAgent(storage, addressWithProtocol, http.DefaultClient, cfg.Key, publicKey)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	metricsAgent.Run(
		ctx,
		time.Duration(cfg.PollInterval)*time.Second,
		time.Duration(cfg.ReportInterval)*time.Second,
		cfg.RateLimit,
	)
}
