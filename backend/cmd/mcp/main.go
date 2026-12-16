package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/kleveres/NotebyNote/backend/config"
	mcpmod "github.com/kleveres/NotebyNote/backend/internal/mcp"
	moderationservice "github.com/kleveres/NotebyNote/backend/internal/service/moderation"
	modstore "github.com/kleveres/NotebyNote/backend/internal/store/moderation"
	"github.com/kleveres/NotebyNote/backend/pkg/postgres"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg := config.FromEnv()

	startupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pg, err := postgres.New(startupCtx, cfg.DatabaseURL)
	if err != nil {
		log.Error("mcp: database connect failed", "error", err)
		os.Exit(1)
	}
	defer func() { _ = pg.Close() }()

	modSvc := moderationservice.New(modstore.New(pg.DB))
	server := mcpmod.NewServer(modSvc)

	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	httpServer := &http.Server{Addr: cfg.MCPAddr, Handler: handler}

	listenErr := make(chan error, 1)
	go func() {
		log.Info("MCP server started", "address", cfg.MCPAddr)
		listenErr <- httpServer.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-listenErr:
		if err != nil && err != http.ErrServerClosed {
			log.Error("mcp: server failed", "error", err)
			os.Exit(1)
		}
		return
	case <-stop:
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("mcp: shutdown failed", "error", err)
	}
	<-listenErr
}
