package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"tuntashq/internal/auth"
	"tuntashq/internal/config"
	"tuntashq/internal/database"
	"tuntashq/internal/fault"
)

func run() error {
	envFile := flag.String("env-file", ".env", "Environment file")
	flag.Parse()
	env, err := config.ReadEnv(*envFile)
	if err != nil {
		return err
	}
	url, err := config.DatabaseURL(env)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	if _, err = auth.Setup(ctx, pool, env["ADMIN_USERNAME"], env["ADMIN_PASSWORD"]); err != nil {
		return fmt.Errorf("admin setup failed (%s); existing accounts are never reset", fault.Code(err))
	}
	fmt.Println("Single admin created (Go).")
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
