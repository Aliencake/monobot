package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/sirupsen/logrus"

	"monobot/internal/config"
	"monobot/internal/storage"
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
	logger := newLogger(stderr, logrus.InfoLevel)

	opts, err := parseOptions(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitSuccess
	}
	if err != nil {
		logger.WithError(err).Error("invalid command line")
		return exitUsage
	}

	cfg, err := config.Load(lookup)
	if err != nil {
		logger.WithError(err).Error("invalid configuration")
		return exitFailure
	}
	logger = newLogger(stderr, cfg.LogLevel, cfg.TelegramBotToken, cfg.MonobankToken)

	database, err := storage.Open(ctx, cfg.DatabasePath)
	if err != nil {
		logger.WithError(err).Error("open database")
		return exitFailure
	}
	defer func() {
		if err := database.Close(); err != nil {
			logger.WithError(err).Error("close database")
		}
	}()
	if err := database.Migrate(ctx); err != nil {
		logger.WithError(err).Error("migrate database schema")
		return exitFailure
	}

	if opts.migrateOnly {
		logger.Info("database schema migration completed")
		return exitSuccess
	}

	logger.WithFields(logrus.Fields{
		"status":        "storage initialized; Monobank and Telegram integrations are not implemented",
		"sync_interval": cfg.SyncInterval,
		"http_timeout":  cfg.HTTPTimeout,
	}).Info("monobot process skeleton started")
	<-ctx.Done()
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
