package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kleveres/NotebyNote/backend/config"
	"github.com/kleveres/NotebyNote/backend/internal/app"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg := config.FromEnv()

	startupCtx, startupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer startupCancel()

	server, closeDB, err := app.New(startupCtx, cfg, log)
	if err != nil {
		log.Error("application startup failed", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := closeDB(); err != nil {
			log.Error("database close failed", "error", err)
		}
	}()

	listenErr := make(chan error, 1)
	go func() {
		log.Info("HTTP server started", "address", cfg.HTTPAddr)
		listenErr <- server.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-listenErr:
		if err != nil && err != http.ErrServerClosed {
			log.Error("HTTP server failed", "error", err)
			os.Exit(1)
		}
		return
	case <-stop:
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("graceful shutdown failed", "error", err)
	}
	<-listenErr
}