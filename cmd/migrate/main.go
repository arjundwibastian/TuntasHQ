package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"tuntashq/internal/config"
	"tuntashq/internal/database"
	"tuntashq/internal/fault"
)

func run() error {
	envFile := flag.String("env-file", ".env", "Environment file")
	directory := flag.String("dir", "src/db/migrations", "Original SQL migration directory")
	flag.Parse()
	env, err := config.ReadEnv(*envFile)
	if err != nil {
		return err
	}
	url, err := config.DatabaseURL(env)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err = database.Migrate(ctx, pool, *directory); err != nil {
		return fmt.Errorf("migration failed (%s); verify connectivity and original migration checksums", fault.Code(err))
	}
	fmt.Println("Migrations applied (Go; existing ledger preserved).")
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
