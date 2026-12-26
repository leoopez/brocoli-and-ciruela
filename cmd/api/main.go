// Command api runs the Brocoli & Ciruela HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/leoopez/brocoli-and-ciruela/internal/config"
	"github.com/leoopez/brocoli-and-ciruela/internal/demo"
	"github.com/leoopez/brocoli-and-ciruela/internal/geocode"
	"github.com/leoopez/brocoli-and-ciruela/internal/httpapi"
	"github.com/leoopez/brocoli-and-ciruela/internal/photos"
	"github.com/leoopez/brocoli-and-ciruela/internal/store"
	"github.com/leoopez/brocoli-and-ciruela/internal/telemetry"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := slog.New(telemetry.NewHandler(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if cfg.DemoUsers > 0 {
		seedDemo(ctx, log, pool, cfg)
	}

	geocoder := geocode.NewNominatim(cfg.GeocoderURL, cfg.GeocoderUserAgent, nil)
	photoStorage, err := photos.NewDisk(cfg.PhotoDir)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr: cfg.Addr(),
		Handler: httpapi.New(store.New(pool), log,
			httpapi.LogPayloads(cfg.LogPayloads, cfg.LogPayloadMaxBytes),
			httpapi.WithGeocoder(geocoder),
			httpapi.WithPhotoStorage(photoStorage),
		),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// seedDemo makes sure the demo owners exist. A failure is logged, not fatal:
// the API is still useful without them.
func seedDemo(ctx context.Context, log *slog.Logger, pool *pgxpool.Pool, cfg config.Config) {
	start := time.Now()
	res, err := demo.Seed(ctx, pool, demo.Areas[cfg.DemoArea], cfg.DemoUsers)
	if err != nil {
		log.Error("demo data not seeded", "err", err)
		return
	}
	log.Info("demo data ready", "area", cfg.DemoArea, "owners", cfg.DemoUsers,
		"added_owners", res.Owners, "added_items", res.Items,
		"added_associations", res.Associations, "added_needs", res.Needs, "added_listings", res.Listings,
		"duration_ms", time.Since(start).Milliseconds())
}
