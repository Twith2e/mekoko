package main

import (
	"context"
	"fmt"
	"log"
	"mekoko/internal/config"
	"mekoko/internal/server"
	"net/http"
	"os"
	"os/signal"
	"time"

	_ "github.com/lib/pq"

	"github.com/joho/godotenv"
)

func run(ctx context.Context) error {
	cfg := config.Load()

	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt)
	defer cancel()

	srv, err := server.NewServer(ctx, cfg)
	if err != nil {
		return err
	}

	errChan := make(chan error, 1)

	go func() {
		err := srv.ListenAndServe()
		if err != nil && err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	select {
	case err := <-errChan:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), time.Second*5)
	defer shutdownCancel()
	return srv.Shutdown(shutdownCtx)
}

// @title						Mekoko API
// @version					1.0
// @description				Backend for the Mekoko shop.
// @description				Every response is wrapped in an envelope: status is "success" or "error", data holds the payload, and error holds a code and message when the request fails. List endpoints also return page, limit and total.
// @description				Product prices (base_price) are in naira. Order, payment, refund and report amounts are in kobo.
// @BasePath					/api/v1
// @schemes					http https
//
// @securityDefinitions.apikey	BearerAuth
// @in							header
// @name						Authorization
// @description				Access token from login, register or refresh, sent as "Bearer <token>".
//
// @tag.name					Auth
// @tag.name					Admin Auth
// @tag.name					Profile
// @tag.name					Products
// @tag.name					Admin Products
// @tag.name					Cart
// @tag.name					Orders
// @tag.name					Admin Orders
// @tag.name					Payments
// @tag.name					Admin Reports
// @tag.name					Waitlist
func main() {
	if err := godotenv.Load(); err != nil {
		log.Println(".env file not found (using system environment)")
	}
	ctx := context.Background()
	if err := run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
}
