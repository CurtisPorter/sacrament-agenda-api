// Command sacrament-program serves an API that fills sacrament meeting
// agendas from free-form text using an OpenRouter model.
package main

//go:generate go run ./cmd/genspec

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sacrament-program/internal/agent"
	"sacrament-program/internal/api"
	"sacrament-program/internal/config"
	"sacrament-program/internal/drive"
	"sacrament-program/internal/program"
	"sacrament-program/web"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	store, err := program.NewStore(cfg.DataDir, cfg.TemplatePath)
	if err != nil {
		log.Fatal(err)
	}
	store.SofficePath = cfg.SofficePath

	extractor := agent.New(cfg.OpenRouterKey, cfg.BaseURL, cfg.Model, cfg.SiteURL, cfg.AppName, cfg.Timeout)
	extractor.Debug = cfg.Debug
	handler := &api.Handler{Extractor: extractor, Store: store}
	if cfg.GoogleDriveEnabled() {
		handler.Drive = drive.New(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRefreshToken, cfg.GoogleDriveFolder)
	}

	mux := http.NewServeMux()
	api.Register(mux, handler)
	mux.Handle("GET /", web.Handler())

	apiKeys := []string{cfg.APIKey, cfg.UIAPIKey}
	var root http.Handler = api.RequireAPIKeys(apiKeys, mux)
	if cfg.Debug {
		root = api.DebugRequestLoggerKeys(apiKeys, root)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           root,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("listening on %s (model %s, data %s, google drive %t)", srv.Addr, cfg.Model, cfg.DataDir, cfg.GoogleDriveEnabled())
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}
}
