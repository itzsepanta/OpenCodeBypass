package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/itzsepanta/OpenCodeBypass/internal/config"
	"github.com/itzsepanta/OpenCodeBypass/internal/keys"
	"github.com/itzsepanta/OpenCodeBypass/internal/proxy"
)

const (
	replayBodyLimit = 8 << 20
	shutdownTimeout = 15 * time.Second
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "OpenCode Hub:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadFromEnv(os.Getenv)
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	manager := keys.NewMemoryManager()
	for _, secret := range cfg.APIKeys {
		info, err := manager.Add(secret)
		if err != nil {
			return fmt.Errorf("load configured API key: %w", err)
		}
		logger.Debug("API key loaded", "key_id", info.ID, "masked_key", info.Masked)
	}

	target, err := url.Parse(cfg.UpstreamBaseURL)
	if err != nil {
		return errors.New("UPSTREAM_BASE_URL could not be parsed")
	}
	baseTransport := http.DefaultTransport.(*http.Transport).Clone()
	baseTransport.ForceAttemptHTTP2 = true
	transport := proxy.NewRetryingTransport(baseTransport, cfg.NetworkRetryAttempts, replayBodyLimit, logger)
	handler := proxy.NewHandler(target, manager, transport, logger)
	server := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen on configured loopback address: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger.Info("gateway listening", "address", cfg.ListenAddr)
	return serve(ctx, server, listener, logger)
}

func serve(ctx context.Context, server *http.Server, listener net.Listener, logger *slog.Logger) error {
	serveErrors := make(chan error, 1)
	go func() {
		serveErrors <- server.Serve(listener)
	}()

	select {
	case err := <-serveErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve HTTP gateway: %w", err)
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		logger.Info("gateway shutting down")
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return fmt.Errorf("shutdown HTTP gateway: %w", err)
		}
		if err := <-serveErrors; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP gateway during shutdown: %w", err)
		}
		logger.Info("gateway stopped")
		return nil
	}
}
