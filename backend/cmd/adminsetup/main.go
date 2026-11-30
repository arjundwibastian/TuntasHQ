package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"tuntashq/internal/config"
	"tuntashq/internal/domain"
	"tuntashq/internal/infrastructure/database"
	"tuntashq/internal/repository/db"
	"tuntashq/internal/usecase"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Administrator created.")
}
func run() error {
	if err := config.Env(); err != nil {
		return err
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	auth, err := usecase.NewAuth(db.New(pool))
	if err != nil {
		return err
	}
	err = auth.Setup(ctx, os.Getenv("ADMIN_USERNAME"), os.Getenv("ADMIN_PASSWORD"))
	if errors.Is(err, domain.Conflict) {
		return errors.New("administrator already exists; no credentials changed")
	}
	return err
}
