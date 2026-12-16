package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/kheguy/collector/internal/audit"
	"github.com/kheguy/collector/internal/config"
	"github.com/kheguy/collector/internal/database"
	"github.com/kheguy/collector/internal/encryption"
	"github.com/kheguy/collector/internal/handler"
	"github.com/kheguy/collector/internal/middlewares"
	"github.com/kheguy/collector/internal/repository"
	"github.com/kheguy/collector/internal/service"
	"github.com/kheguy/collector/internal/templates"
)

var buildVersion string = "N/A"
var buildDate string = "N/A"
var buildCommit string = "N/A"

func main() {
	fmt.Printf("Build version: %s\nBuild date: %s\nBuild commit: %s\n", buildVersion, buildDate, buildCommit)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	cfg, cfgErr := config.LoadServer()

	if cfgErr != nil {
		return fmt.Errorf("config loading error: %w", cfgErr)
	}

	privateKey, err := encryption.LoadPrivateKey(cfg.CryptoKey)
	if err != nil {
		return fmt.Errorf("private key loading error: %w", err)
	}

	renderer, tempErr := templates.MakeNewTemplateRenderer()
	if tempErr != nil {
		return fmt.Errorf("template loading error: %w", tempErr)
	}

	r := chi.NewRouter()
	r.Use(middlewares.WithLogging)
	r.Use(middlewares.WithSignature(cfg.Key))
	r.Use(middlewares.WithDecryption(privateKey))
	r.Use(middlewares.WithGzip)

	var cancelSave context.CancelFunc = func() {}
	var saveWG sync.WaitGroup
	defer func() {
		cancelSave()
		saveWG.Wait()
	}()
	var storage service.Storage
	var pinger handler.Pinger
	if cfg.DBAddress != "" {
		dbClient, err := database.NewClient(context.Background(), cfg.DBAddress)
		if err != nil {
			return fmt.Errorf("database initialization error: %w", err)
		}
		defer dbClient.Close()

		storage = dbClient.Storage()
		pinger = dbClient
	} else {
		memoryStorage := repository.NewMemoryStorage()
		storage = memoryStorage
		pinger = memoryStorage

		fileProccessor := repository.NewFileProcessor(cfg.FileStoragePath)
		if cfg.Restore || cfg.StoreInterval > 0 {
			pinger = fileProccessor
		}

		if cfg.Restore {
			restoredData, err := fileProccessor.Restore()
			if err != nil {
				return fmt.Errorf("metrics restore error: %w", err)
			}
			if err := storage.SetAll(context.Background(), restoredData); err != nil {
				return fmt.Errorf("metrics restore error: %w", err)
			}
		}

		saveCtx, cancel := context.WithCancel(context.Background())
		cancelSave = cancel

		if cfg.StoreInterval > 0 {
			saveWG.Add(1)
			go func() {
				defer saveWG.Done()
				ticker := time.NewTicker(time.Duration(cfg.StoreInterval) * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-ticker.C:
						data, err := storage.GetAll(context.Background())
						if err != nil {
							log.Printf("Metrics save error: %v", err)
						}
						if err := fileProccessor.Save(data); err != nil {
							log.Printf("Metrics save error: %v", err)
						}
					case <-saveCtx.Done():
						data, err := storage.GetAll(context.Background())
						if err != nil {
							log.Printf("Final metrics save error: %v", err)
						}
						if err := fileProccessor.Save(data); err != nil {
							log.Printf("Final metrics save error: %v", err)
						}
						return
					}
				}
			}()
		}
	}

	healthHandler := handler.MakeNewHealthHandler(pinger)
	r.Get(`/ping`, healthHandler.PingHandler)

	metricsService := service.MakeNewMetricsService(storage)

	var observers []audit.Observer
	if cfg.AuditFile != "" {
		fileObserver, err := audit.NewFileObserver(cfg.AuditFile)
		if err != nil {
			return fmt.Errorf("audit file initialization error: %w", err)
		}
		defer fileObserver.Close()
		observers = append(observers, fileObserver)
	}
	if cfg.AuditURL != "" {
		httpObserver, err := audit.NewHTTPObserver(cfg.AuditURL)
		if err != nil {
			return fmt.Errorf("audit URL initialization error: %w", err)
		}
		observers = append(observers, httpObserver)
	}

	metricsHandler := handler.MakeNewMetricsHandler(metricsService, renderer, observers...)

	r.Post(`/update/{type}/{name}/{value}`, metricsHandler.UpdateHandler)
	r.Post(`/update`, metricsHandler.JSONUpdateHandler)
	r.Post(`/update/`, metricsHandler.JSONUpdateHandler)
	r.Post(`/updates`, metricsHandler.JSONBatchUpdateHandler)
	r.Post(`/updates/`, metricsHandler.JSONBatchUpdateHandler)
	r.Get(`/value/{type}/{name}`, metricsHandler.ValueHandler)
	r.Post(`/value`, metricsHandler.JSONValueHandler)
	r.Post(`/value/`, metricsHandler.JSONValueHandler)

	r.Get(`/`, metricsHandler.HTMLListHandler)

	server := &http.Server{
		Addr:    cfg.Address,
		Handler: r,
	}

	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("Server started on %s\n", cfg.Address)
		serverErrors <- server.ListenAndServe()
	}()

	var serverErr error
	select {
	case serverErr = <-serverErrors:
	case <-ctx.Done():
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("Server shutdown error: %v", err)
		if err := server.Close(); err != nil {
			log.Printf("Server close error: %v", err)
		}
	}
	if serverErr == nil {
		serverErr = <-serverErrors
	}

	auditCtx, cancelAudit := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelAudit()
	if err := metricsHandler.ShutdownAudit(auditCtx); err != nil {
		log.Printf("Audit shutdown error: %v", err)
	}

	if serverErr != nil && !errors.Is(serverErr, http.ErrServerClosed) {
		return serverErr
	}
	return nil
}
