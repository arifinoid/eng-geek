package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/arifinoid/eng-geek/apps/api/internal/api"
	"github.com/arifinoid/eng-geek/apps/api/internal/assessment"
	"github.com/arifinoid/eng-geek/apps/api/internal/attempt"
	"github.com/arifinoid/eng-geek/apps/api/internal/config"
	"github.com/arifinoid/eng-geek/apps/api/internal/dashboard"
	"github.com/arifinoid/eng-geek/apps/api/internal/feedback"
	"github.com/arifinoid/eng-geek/apps/api/internal/plan"
	"github.com/arifinoid/eng-geek/apps/api/internal/progress"
	"github.com/arifinoid/eng-geek/apps/api/internal/srs"
	"github.com/arifinoid/eng-geek/apps/api/internal/store"
	"github.com/arifinoid/eng-geek/apps/api/internal/writing"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg := config.Load()

	if cfg.DatabaseURL == "" {
		logger.Error("DATABASE_URL is required")
		os.Exit(1)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		logger.Error("ping database", "err", err)
		os.Exit(1)
	}

	queries := store.New(pool)
	progressSvc := progress.NewService(pool, queries)
	dashboardSvc := dashboard.NewService(queries)
	attemptSvc := attempt.NewService(pool, queries)
	feedbackProvider := feedback.NewAnthropic(cfg.AnthropicAPIKey, cfg.AnthropicModel)
	writingSvc := writing.NewService(queries, feedbackProvider, attemptSvc)
	apiServer := api.NewServer(
		queries,
		attemptSvc,
		dashboardSvc,
		assessment.NewService(pool, queries, progressSvc),
		progressSvc,
		plan.NewService(dashboardSvc, srs.NewService(queries)),
		srs.NewService(queries),
		writingSvc,
		logger,
	)

	mux := http.NewServeMux()
	// No method in the mount pattern: the API mux owns the method routing.
	mux.Handle("/api/v1/", apiServer.Handler())
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/id", http.StatusTemporaryRedirect)
	})
	mux.Handle("/", http.FileServer(http.Dir(cfg.StaticDir)))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("api listening", "addr", srv.Addr, "static_dir", cfg.StaticDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown error", "err", err)
	}
}
