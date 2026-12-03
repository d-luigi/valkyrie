package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/strata-ner/backend/internal/api"
	"github.com/strata-ner/backend/internal/config"
	"github.com/strata-ner/backend/internal/store"
)

func main() {
	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var st store.Store
	if cfg.DatabaseURL != "" {
		pgStore, err := store.NewPostgresStore(ctx, cfg.DatabaseURL, cfg.SeedFile)
		if err != nil {
			log.Printf("WARN: failed to connect PostgreSQL (%v); falling back to seed store", err)
		} else {
			st = pgStore
		}
	}
	if st == nil {
		seedStore, err := store.NewSeedStore(cfg.SeedFile, cfg.ModelsDir)
		if err != nil {
			log.Fatalf("failed to load seed store from %s: %v", cfg.SeedFile, err)
		}
		refreshCtx, refreshCancel := context.WithTimeout(context.Background(), 20*time.Second)
		updated := seedStore.RefreshLiveRainfall(refreshCtx)
		refreshCancel()
		log.Printf("Live Open-Meteo rainfall synced for %d corridors (mode=%s)", updated, seedStore.Mode())

		// Keep live Open-Meteo precipitation synced every 15 minutes
		go func() {
			ticker := time.NewTicker(15 * time.Minute)
			defer ticker.Stop()
			for range ticker.C {
				c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				seedStore.RefreshLiveRainfall(c)
				cancel()
			}
		}()

		st = seedStore
	}
	defer st.Close()

	router := gin.Default()
	srv := api.NewServer(st, cfg.ModelsDir)
	srv.RegisterRoutes(router, cfg.CORSOrigins)

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("VALKRYE API listening on :%s (storage=%s)", cfg.Port, st.Mode())
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
