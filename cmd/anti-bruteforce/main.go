package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/varexsk/anti-bruteforce/internal/app"
	"github.com/varexsk/anti-bruteforce/internal/config"
	"github.com/varexsk/anti-bruteforce/internal/logger"
	"github.com/varexsk/anti-bruteforce/internal/ratelimit"
	internalgrpc "github.com/varexsk/anti-bruteforce/internal/server/grpc"
	"github.com/varexsk/anti-bruteforce/internal/storage/postgres"
)

const (
	startupTimeout = 5 * time.Second
	stopTimeout    = 5 * time.Second
)

var configFile string

func init() {
	flag.StringVar(&configFile, "config", "/etc/anti-bruteforce/config.yaml", "Path to configuration file")
}

func main() {
	flag.Parse()

	if flag.Arg(0) == "version" {
		printVersion()
		return
	}

	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.New(configFile)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logg, closeLog, err := logger.Open(cfg.Logger.Level, cfg.Logger.Output)
	if err != nil {
		return fmt.Errorf("create logger: %w", err)
	}
	defer func() { _ = closeLog() }()

	st := postgres.New(cfg.Database.DSN())
	if err := connect(st); err != nil {
		return err
	}
	defer st.Close()

	limiter := ratelimit.New(ratelimit.Config{
		Login:    cfg.RateLimit.Login,
		Password: cfg.RateLimit.Password,
		IP:       cfg.RateLimit.IP,
		Interval: cfg.RateLimit.Interval,
	})

	application := app.New(st, limiter)
	if err := load(application); err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	go limiter.RunCleanup(ctx, cfg.RateLimit.CleanupInterval)

	grpcServer := internalgrpc.New(logg, application, cfg.GRPC.Address())

	errCh := make(chan error, 1)
	go func() { errCh <- grpcServer.Start(ctx) }()

	logg.Info("anti-bruteforce is running", "addr", cfg.GRPC.Address(),
		"limits", fmt.Sprintf("login=%d password=%d ip=%d per %s",
			cfg.RateLimit.Login, cfg.RateLimit.Password, cfg.RateLimit.IP, cfg.RateLimit.Interval))

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("grpc server: %w", err)
		}
	}

	stopCtx, stopCancel := context.WithTimeout(context.Background(), stopTimeout)
	defer stopCancel()
	grpcServer.Stop(stopCtx)

	logg.Info("anti-bruteforce stopped")
	return nil
}

func connect(st *postgres.Storage) error {
	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()

	if err := st.Connect(ctx); err != nil {
		return fmt.Errorf("connect to db: %w", err)
	}
	return nil
}

func load(application *app.App) error {
	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()

	if err := application.Load(ctx); err != nil {
		return fmt.Errorf("load lists: %w", err)
	}
	return nil
}
