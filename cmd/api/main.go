package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"

	"example.com/taskservice/internal/infrastructure/config"
	"example.com/taskservice/internal/infrastructure/postgres"

	transporthttp "example.com/taskservice/internal/transport/http"
	swaggerdocs "example.com/taskservice/internal/transport/http/docs"
	httphandlers "example.com/taskservice/internal/transport/http/handlers"
	"example.com/taskservice/internal/usecase/task"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config", "error", err)
		os.Exit(1)
	}
	if err := cfg.Validate(); err != nil {
		logger.Error("validate config", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	migrateCtx, cancel := context.WithTimeout(ctx, cfg.MigrateTimeout)
	defer cancel()
	if err := postgres.RunMigrations(migrateCtx, cfg.DatabaseDSN()); err != nil {
		logger.Error("run migrations", "error", err)
		os.Exit(1)
	}

	pool, err := postgres.NewPool(ctx, cfg)
	if err != nil {
		logger.Error("open postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	txManager := postgres.NewTxManager(pool)
	taskRepo := postgres.NewTaskRepository()
	recurrenceRepo := postgres.NewRecurrenceRepository()
	taskUsecase := task.NewTaskService(taskRepo, recurrenceRepo, txManager, pool)
	taskHandler := httphandlers.NewTaskHandler(taskUsecase)
	docsHandler, err := swaggerdocs.NewHandler()
	if err != nil {
		logger.Error("init swagger docs", "error", err)
		os.Exit(1)
	}
	router := transporthttp.NewRouter(taskHandler, docsHandler, logger)

	server := &http.Server{
		Addr:              ":" + cfg.ServerPort,
		Handler:           router,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown http server", "error", err)
		}
	}()

	logger.Info("http server started", "addr", server.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("listen and serve", "error", err)
		os.Exit(1)
	}
}
