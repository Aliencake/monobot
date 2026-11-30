package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"monobot/internal/config"
	"monobot/internal/monobank"
	"monobot/internal/statements"
	"monobot/internal/storage"
	"monobot/internal/telegram"
)

const (
	exitSuccess = 0
	exitFailure = 1
	exitUsage   = 2
)

type options struct {
	migrateOnly bool
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	exitCode := run(ctx, os.Args[1:], os.LookupEnv, os.Stderr)
	stop()
	if exitCode != exitSuccess {
		os.Exit(exitCode)
	}
}

func run(ctx context.Context, args []string, lookup config.LookupEnv, stderr io.Writer) int {
	logger := newLogger(stderr, slog.LevelInfo)

	opts, err := parseOptions(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitSuccess
	}
	if err != nil {
		logger.Error("invalid command line", "error", err)
		return exitUsage
	}

	cfg, err := config.Load(lookup)
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		return exitFailure
	}
	logger = newLogger(stderr, cfg.LogLevel, cfg.TelegramBotToken, cfg.MonobankToken)

	database, err := storage.Open(ctx, cfg.DatabasePath)
	if err != nil {
		logger.Error("open database", "error", err)
		return exitFailure
	}
	defer func() {
		if err := database.Close(); err != nil {
			logger.Error("close database", "error", err)
		}
	}()
	if err := database.Migrate(ctx); err != nil {
		logger.Error("migrate database schema", "error", err)
		return exitFailure
	}

	if opts.migrateOnly {
		logger.Info("database schema migration completed")
		return exitSuccess
	}

	monobankClient, err := monobank.NewClient(monobank.Options{
		Token:          cfg.MonobankToken,
		RequestTimeout: cfg.HTTPTimeout,
	})
	if err != nil {
		logger.Error("initialize Monobank client", "error", err)
		return exitFailure
	}
	synchronizer, err := statements.NewService(statements.Options{
		Store:                database,
		Client:               monobankClient,
		SyncInterval:         cfg.SyncInterval,
		ValidateAccountCount: cfg.ValidateAccountCount,
		Logger:               logger,
	})
	if err != nil {
		logger.Error("initialize statement synchronization", "error", err)
		return exitFailure
	}

	runCtx, cancel := context.WithCancel(ctx)
	telegramBot, err := telegram.New(runCtx, telegram.Options{
		Token:          cfg.TelegramBotToken,
		AllowedUserID:  cfg.TelegramAllowedUserID,
		RequestTimeout: cfg.HTTPTimeout,
		Logger:         logger,
	})
	if err != nil {
		cancel()
		if ctx.Err() != nil {
			logger.Info("monobot stopped after cancellation")
			return exitSuccess
		}
		logger.Error("initialize Telegram bot", "error", err)
		return exitFailure
	}

	logger.Info("monobot services started",
		"sync_interval", cfg.SyncInterval,
		"http_timeout", cfg.HTTPTimeout,
	)
	serviceResults := make(chan error, 2)
	go func() {
		serviceResults <- telegramBot.Run()
	}()
	go func() {
		serviceResults <- synchronizer.RunScheduler(runCtx)
	}()

	runErr := <-serviceResults
	cancel()
	otherErr := <-serviceResults
	if runErr == nil {
		runErr = otherErr
	}
	if runErr != nil {
		logger.Error("monobot service stopped", "error", runErr)
		return exitFailure
	}
	logger.Info("monobot stopped after cancellation")
	return exitSuccess
}

func parseOptions(args []string, output io.Writer) (options, error) {
	flags := flag.NewFlagSet("monobot", flag.ContinueOnError)
	flags.SetOutput(output)
	migrateOnly := flags.Bool("migrate-only", false, "apply database migrations and exit")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() != 0 {
		return options{}, fmt.Errorf("positional arguments are not supported")
	}
	return options{migrateOnly: *migrateOnly}, nil
}
