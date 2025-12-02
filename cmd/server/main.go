package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"shorter-url/internal/config"
	"shorter-url/internal/core"
	httpserver "shorter-url/internal/http"
	applog "shorter-url/internal/log"
	"shorter-url/internal/store"
)

const shutdownTimeout = 5 * time.Second

func main() {
	cfg := config.Load()

	logger := applog.New(cfg.LogLevel)

	urlStore := store.NewMemoryStore()
	service := core.NewService(urlStore)

	engine := httpserver.NewRouter(logger, service, cfg.APIKey)

	serverAddr := fmt.Sprintf(":%s", cfg.Port)
	srv := &http.Server{
		Addr:    serverAddr,
		Handler: engine,
	}

	go func() {
		logger.Info("server.starting", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server.listen_failed", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	logger.Info("server.shutting_down")
	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("server.shutdown_failed", "error", err)
	}
	logger.Info("server.stopped")
}
