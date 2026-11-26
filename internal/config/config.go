// Package config parses and validates monobot's process environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sirupsen/logrus"
)

const (
	// DefaultDatabasePath is the local SQLite database location.
	DefaultDatabasePath = "./data/monobot.db"
	// DefaultSyncInterval is the delay after one sync run before the next run.
	DefaultSyncInterval = 8 * time.Hour
	// DefaultHTTPTimeout bounds each outbound HTTP request.
	DefaultHTTPTimeout = 15 * time.Second
	// KyivLocationName is the fixed timezone for bank and report boundaries.
	KyivLocationName = "Europe/Kyiv"

	minimumSyncInterval = time.Minute
)

// LookupEnv returns an environment value and whether it was set.
type LookupEnv func(string) (string, bool)

// Config contains validated process configuration. Secret fields must never be logged.
type Config struct {
	TelegramBotToken      string
	TelegramAllowedUserID int64
	MonobankToken         string
	DatabasePath          string
	SyncInterval          time.Duration
	LogLevel              logrus.Level
	HTTPTimeout           time.Duration
	KyivLocation          *time.Location
}

// FromEnv loads configuration from the current process environment.
func FromEnv() (Config, error) {
	return Load(os.LookupEnv)
}

// Load parses configuration using lookup. It never includes environment values in errors.
func Load(lookup LookupEnv) (Config, error) {
	if lookup == nil {
		return Config{}, fmt.Errorf("environment lookup is required")
	}

	telegramToken, err := requiredSecret(lookup, "TELEGRAM_BOT_TOKEN")
	if err != nil {
		return Config{}, err
	}

	allowedUserID, err := requiredPositiveInt64(lookup, "TELEGRAM_ALLOWED_USER_ID")
	if err != nil {
		return Config{}, err
	}

	monobankToken, err := requiredSecret(lookup, "MONOBANK_TOKEN")
	if err != nil {
		return Config{}, err
	}

	syncInterval, err := positiveDuration(optionalValue(lookup, "SYNC_INTERVAL", "8h"), "SYNC_INTERVAL")
	if err != nil {
		return Config{}, err
	}
	if syncInterval < minimumSyncInterval {
		return Config{}, fmt.Errorf("SYNC_INTERVAL must be at least 1m")
	}

	httpTimeout, err := positiveDuration(optionalValue(lookup, "HTTP_TIMEOUT", "15s"), "HTTP_TIMEOUT")
	if err != nil {
		return Config{}, err
	}

	var logLevel logrus.Level
	rawLevel := strings.ToLower(optionalValue(lookup, "LOG_LEVEL", "info"))
	switch rawLevel {
	case "debug":
		logLevel = logrus.DebugLevel
	case "info":
		logLevel = logrus.InfoLevel
	case "warn":
		logLevel = logrus.WarnLevel
	case "error":
		logLevel = logrus.ErrorLevel
	default:
		return Config{}, fmt.Errorf("LOG_LEVEL must be one of debug, info, warn, error")
	}

	kyivLocation, err := time.LoadLocation(KyivLocationName)
	if err != nil {
		return Config{}, fmt.Errorf("load fixed %s timezone: %w", KyivLocationName, err)
	}

	return Config{
		TelegramBotToken:      telegramToken,
		TelegramAllowedUserID: allowedUserID,
		MonobankToken:         monobankToken,
		DatabasePath:          optionalValue(lookup, "DATABASE_PATH", DefaultDatabasePath),
		SyncInterval:          syncInterval,
		LogLevel:              logLevel,
		HTTPTimeout:           httpTimeout,
		KyivLocation:          kyivLocation,
	}, nil
}

// ValidateAccountCount checks that the configured interval can accommodate every
// discovered account at the shared API rate of one request per minute.
func (c Config) ValidateAccountCount(accountCount int) error {
	if accountCount < 0 {
		return fmt.Errorf("account count must not be negative")
	}
	if accountCount == 0 {
		return nil
	}
	if int64(accountCount) > int64(c.SyncInterval/minimumSyncInterval) {
		return fmt.Errorf("SYNC_INTERVAL must allow at least one minute per account")
	}
	return nil
}

func requiredSecret(lookup LookupEnv, name string) (string, error) {
	value, ok := lookup(name)
	if !ok || strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	if strings.IndexFunc(value, unicode.IsSpace) >= 0 {
		return "", fmt.Errorf("%s must not contain whitespace", name)
	}
	return value, nil
}

func requiredPositiveInt64(lookup LookupEnv, name string) (int64, error) {
	value, ok := lookup(name)
	if !ok || strings.TrimSpace(value) == "" {
		return 0, fmt.Errorf("%s is required", name)
	}

	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return parsed, nil
}

func optionalValue(lookup LookupEnv, name, fallback string) string {
	value, ok := lookup(name)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func positiveDuration(value, name string) (time.Duration, error) {
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid Go duration", name)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", name)
	}
	return parsed, nil
}
