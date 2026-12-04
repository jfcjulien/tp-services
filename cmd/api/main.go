// Point d'entrée : charge la configuration, ouvre la base, branche Docker et démarre le serveur.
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

	"tp-services/internal/config"
	"tp-services/internal/controllers"
	"tp-services/internal/docker"
	"tp-services/internal/routes"
	"tp-services/internal/store"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("arrêt sur erreur", "erreur", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("ouverture de la base : %w", err)
	}
	defer st.Close()

	h := &controllers.Services{Store: st, Docker: docker.New(cfg.DockerHost)}
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           routes.New(cfg, h),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Arrêt propre sur Ctrl+C ou SIGTERM (systemd).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info("serveur démarré", "port", cfg.Port)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		slog.Info("arrêt demandé")
		return srv.Shutdown(shutdownCtx)
	}
}
