package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tuntashq/internal/app"
	"tuntashq/internal/config"
	"tuntashq/internal/database"
	"tuntashq/internal/fault"
	"tuntashq/internal/worker"
)

func run() error {
	envFile := flag.String("env-file", ".env", "Environment file (existing OS environment takes precedence)")
	flag.Parse()
	env, err := config.ReadEnv(*envFile)
	if err != nil {
		return err
	}
	cfg, err := config.Load(env)
	if err != nil {
		return err
	}
	logger := config.Logger(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	pool, err := database.Open(startup, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err = pool.Ping(startup); err != nil {
		return fmt.Errorf("database readiness failed (%s)", fault.Code(err))
	}
	application, err := app.New(cfg, pool, logger, app.Options{})
	if err != nil {
		return fmt.Errorf("application setup failed (%s)", fault.Code(err))
	}
	if _, err = application.Conversations.ExpireDue(startup); err != nil {
		return fmt.Errorf("expiration recovery failed (%s)", fault.Code(err))
	}
	if err = application.Outbox.Recover(startup); err != nil {
		return fmt.Errorf("outbox recovery failed (%s)", fault.Code(err))
	}
	listener, err := net.Listen("tcp", cfg.Address())
	if err != nil {
		return fmt.Errorf("HTTP listen failed (%s)", fault.Code(err))
	}
	server := &http.Server{Handler: application.Handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	workerContext, cancelWorker := context.WithCancel(context.Background())
	defer cancelWorker()
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		worker.Run(workerContext, application.Conversations, application.Outbox, logger)
	}()
	serving := make(chan error, 1)
	go func() { serving <- server.Serve(listener) }()
	logger.Info("server_listening", "runtime", "go", "host", cfg.Host, "port", cfg.Port)
	select {
	case <-ctx.Done():
	case err = <-serving:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	}
	shutdown, finish := context.WithTimeout(context.Background(), 20*time.Second)
	defer finish()
	shutdownErr := server.Shutdown(shutdown)
	if shutdownErr != nil {
		_ = server.Close()
	}
	cancelWorker()
	<-workerDone
	logger.Info("server_stopped")
	if err != nil {
		return fmt.Errorf("HTTP server failed (%s)", fault.Code(err))
	}
	if shutdownErr != nil {
		return fmt.Errorf("HTTP shutdown deadline exceeded")
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
