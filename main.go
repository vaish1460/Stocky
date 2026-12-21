package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/sirupsen/logrus"
	"net/http"
	"os"
	"os/signal"
	"stocky/config"
	"stocky/handlers"
	"stocky/repository"
	"stocky/services"
	"syscall"
	"time"
)

func run(log *logrus.Logger) error {
	cfg, e := config.Load()
	if e != nil {
		return e
	}
	log.SetLevel(cfg.Level)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db, e := sql.Open("pgx", cfg.DSN)
	if e != nil {
		return errors.New("invalid database configuration")
	}
	defer db.Close()
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	if e = db.PingContext(ctx); e != nil {
		return errors.New("database connection failed")
	}
	store := repository.Store{DB: db}
	svc := services.Service{Store: store, Fees: cfg.Fees, Stale: cfg.Stale}
	api := handlers.API{Service: svc, Log: log}
	server := http.Server{Addr: ":" + cfg.Port, Handler: api.Router(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second}
	worker := make(chan struct{})
	go func() {
		defer close(worker)
		services.RunPricing(ctx, store, services.MockProvider{}, cfg.Refresh, log)
	}()
	exited := make(chan error, 1)
	go func() { exited <- server.ListenAndServe() }()
	select {
	case <-ctx.Done():
	case e = <-exited:
	}
	cancel()
	end, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	shutdown := server.Shutdown(end)
	<-worker
	if e != nil && !errors.Is(e, http.ErrServerClosed) {
		return fmt.Errorf("listen: %w", e)
	}
	return shutdown
}
func main() {
	log := logrus.New()
	log.SetFormatter(&logrus.JSONFormatter{})
	if e := run(log); e != nil {
		log.Fatal(e)
	}
}
