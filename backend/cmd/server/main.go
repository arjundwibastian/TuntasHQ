package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"tuntashq/internal/config"
	"tuntashq/internal/handler"
	"tuntashq/internal/infrastructure/database"
	"tuntashq/internal/infrastructure/httpclient"
	"tuntashq/internal/repository/db"
	apihttp "tuntashq/internal/transport/http"
	"tuntashq/internal/usecase"
	"tuntashq/internal/worker"
	"tuntashq/migrations"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err.Error())
		os.Exit(1)
	}
}
func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, finish := context.WithTimeout(signals, 30*time.Second)
	defer finish()
	pool, err := database.Open(startup, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := migrations.Check(startup, pool); err != nil {
		return err
	}
	repo := db.New(pool)
	auth, err := usecase.NewAuth(repo)
	if err != nil {
		return err
	}
	reporters := usecase.NewReporters(repo)
	tickets := usecase.NewTickets(repo)
	reporting := usecase.NewReporting(repo)
	meta := httpclient.NewMeta(cfg.Meta, &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }})
	if err := worker.ExpireDue(startup, reporting); err != nil {
		return err
	}
	fail := handler.Errors(logger)
	router := apihttp.NewRouter(handler.NewAuth(auth, fail, cfg.Secure), handler.NewReporters(reporters, fail), handler.NewTickets(tickets, fail), handler.NewWebhook(reporting, meta, fail), auth, pool.Ping, apihttp.RouterOptions{Origin: cfg.Origin, Secure: cfg.Secure, TrustedProxy: cfg.TrustedProxy}, logger)
	server := &http.Server{Addr: cfg.Address, Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 16 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		return err
	}
	var workers sync.WaitGroup
	services, cancel := context.WithCancel(signals)
	defer cancel()
	workers.Go(func() { worker.Expirations(services, reporting, logger) })
	if meta.Enabled() {
		outbox := usecase.NewOutbox(repo, meta)
		workers.Go(func() { worker.Deliveries(services, outbox, logger) })
	} else if cfg.MetaWarning != "" {
		logger.Warn("Meta integration is disabled", "reason", cfg.MetaWarning)
	} else {
		logger.Info("Meta integration is disabled")
	}
	outcome := make(chan error, 1)
	go func() { outcome <- server.Serve(listener) }()
	logger.Info("TuntasHQ is listening", "address", cfg.Address)
	select {
	case <-signals.Done():
	case err = <-outcome:
	}
	cancel()
	shutdown, end := context.WithTimeout(context.Background(), 16*time.Second)
	defer end()
	shutdownErr := server.Shutdown(shutdown)
	if shutdownErr != nil {
		_ = server.Close()
	}
	workers.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return errors.Join(err, shutdownErr)
}
