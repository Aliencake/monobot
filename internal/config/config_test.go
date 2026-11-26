package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"

	"monobot/internal/config"
)

const (
	testTelegramToken = "telegram-test-secret"
	testMonobankToken = "monobank-test-secret"
)

func TestLoadDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(lookup(validEnvironment()))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.TelegramBotToken != testTelegramToken {
		t.Errorf("TelegramBotToken was not preserved")
	}
	if cfg.TelegramAllowedUserID != 123456789 {
		t.Errorf("TelegramAllowedUserID = %d, want 123456789", cfg.TelegramAllowedUserID)
	}
	if cfg.MonobankToken != testMonobankToken {
		t.Errorf("MonobankToken was not preserved")
	}
	if cfg.DatabasePath != config.DefaultDatabasePath {
		t.Errorf("DatabasePath = %q, want %q", cfg.DatabasePath, config.DefaultDatabasePath)
	}
	if cfg.SyncInterval != 8*time.Hour {
		t.Errorf("SyncInterval = %v, want 8h", cfg.SyncInterval)
	}
	if cfg.HTTPTimeout != 15*time.Second {
		t.Errorf("HTTPTimeout = %v, want 15s", cfg.HTTPTimeout)
	}
	if cfg.LogLevel != logrus.InfoLevel {
		t.Errorf("LogLevel = %v, want info", cfg.LogLevel)
	}
	if cfg.KyivLocation == nil || cfg.KyivLocation.String() != config.KyivLocationName {
		t.Errorf("KyivLocation = %v, want %s", cfg.KyivLocation, config.KyivLocationName)
	}
}

func TestLoadExplicitValues(t *testing.T) {
	t.Parallel()

	environment := validEnvironment()
	environment["DATABASE_PATH"] = "/var/lib/monobot/monobot.db"
	environment["SYNC_INTERVAL"] = "12h30m"
	environment["HTTP_TIMEOUT"] = "20s"
	environment["LOG_LEVEL"] = "DEBUG"
	environment["TZ"] = "UTC"
	environment["TIME_ZONE"] = "UTC"

	cfg, err := config.Load(lookup(environment))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.DatabasePath != "/var/lib/monobot/monobot.db" {
		t.Errorf("DatabasePath = %q", cfg.DatabasePath)
	}
	if cfg.SyncInterval != 12*time.Hour+30*time.Minute {
		t.Errorf("SyncInterval = %v, want 12h30m", cfg.SyncInterval)
	}
	if cfg.HTTPTimeout != 20*time.Second {
		t.Errorf("HTTPTimeout = %v, want 20s", cfg.HTTPTimeout)
	}
	if cfg.LogLevel != logrus.DebugLevel {
		t.Errorf("LogLevel = %v, want debug", cfg.LogLevel)
	}
	if cfg.KyivLocation.String() != config.KyivLocationName {
		t.Errorf("KyivLocation = %v, environment must not override it", cfg.KyivLocation)
	}
}

func TestLoadRejectsInvalidEnvironment(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mutate func(map[string]string)
		want   string
	}{
		{
			name: "missing Telegram token",
			mutate: func(environment map[string]string) {
				delete(environment, "TELEGRAM_BOT_TOKEN")
			},
			want: "TELEGRAM_BOT_TOKEN",
		},
		{
			name: "blank Telegram token",
			mutate: func(environment map[string]string) {
				environment["TELEGRAM_BOT_TOKEN"] = "  \t"
			},
			want: "TELEGRAM_BOT_TOKEN",
		},
		{
			name: "Telegram token with surrounding whitespace",
			mutate: func(environment map[string]string) {
				environment["TELEGRAM_BOT_TOKEN"] = " token "
			},
			want: "TELEGRAM_BOT_TOKEN",
		},
		{
			name: "Monobank token with internal whitespace",
			mutate: func(environment map[string]string) {
				environment["MONOBANK_TOKEN"] = "invalid token"
			},
			want: "MONOBANK_TOKEN",
		},
		{
			name: "missing allowed user",
			mutate: func(environment map[string]string) {
				delete(environment, "TELEGRAM_ALLOWED_USER_ID")
			},
			want: "TELEGRAM_ALLOWED_USER_ID",
		},
		{
			name: "non-numeric allowed user",
			mutate: func(environment map[string]string) {
				environment["TELEGRAM_ALLOWED_USER_ID"] = "not-a-number"
			},
			want: "positive integer",
		},
		{
			name: "zero allowed user",
			mutate: func(environment map[string]string) {
				environment["TELEGRAM_ALLOWED_USER_ID"] = "0"
			},
			want: "positive integer",
		},
		{
			name: "negative allowed user",
			mutate: func(environment map[string]string) {
				environment["TELEGRAM_ALLOWED_USER_ID"] = "-123"
			},
			want: "positive integer",
		},
		{
			name: "missing Monobank token",
			mutate: func(environment map[string]string) {
				delete(environment, "MONOBANK_TOKEN")
			},
			want: "MONOBANK_TOKEN",
		},
		{
			name: "invalid sync duration",
			mutate: func(environment map[string]string) {
				environment["SYNC_INTERVAL"] = "8 hours"
			},
			want: "valid Go duration",
		},
		{
			name: "negative sync duration",
			mutate: func(environment map[string]string) {
				environment["SYNC_INTERVAL"] = "-1h"
			},
			want: "greater than zero",
		},
		{
			name: "sync duration below API spacing",
			mutate: func(environment map[string]string) {
				environment["SYNC_INTERVAL"] = "59s"
			},
			want: "at least 1m",
		},
		{
			name: "invalid HTTP timeout",
			mutate: func(environment map[string]string) {
				environment["HTTP_TIMEOUT"] = "forever"
			},
			want: "valid Go duration",
		},
		{
			name: "zero HTTP timeout",
			mutate: func(environment map[string]string) {
				environment["HTTP_TIMEOUT"] = "0s"
			},
			want: "greater than zero",
		},
		{
			name: "invalid log level",
			mutate: func(environment map[string]string) {
				environment["LOG_LEVEL"] = "verbose"
			},
			want: "debug, info, warn, error",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			environment := validEnvironment()
			test.mutate(environment)

			_, err := config.Load(lookup(environment))
			if err == nil {
				t.Fatal("Load() error = nil, want validation failure")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("Load() error = %q, want it to contain %q", err, test.want)
			}
			if strings.Contains(err.Error(), testTelegramToken) || strings.Contains(err.Error(), testMonobankToken) {
				t.Errorf("Load() error leaked a secret: %q", err)
			}
		})
	}
}

func TestValidateAccountCount(t *testing.T) {
	t.Parallel()

	cfg := config.Config{SyncInterval: 3 * time.Minute}
	for _, accountCount := range []int{0, 1, 3} {
		if err := cfg.ValidateAccountCount(accountCount); err != nil {
			t.Errorf("ValidateAccountCount(%d) error = %v", accountCount, err)
		}
	}
	for _, accountCount := range []int{-1, 4} {
		if err := cfg.ValidateAccountCount(accountCount); err == nil {
			t.Errorf("ValidateAccountCount(%d) error = nil, want failure", accountCount)
		}
	}
}

func validEnvironment() map[string]string {
	return map[string]string{
		"TELEGRAM_BOT_TOKEN":       testTelegramToken,
		"TELEGRAM_ALLOWED_USER_ID": "123456789",
		"MONOBANK_TOKEN":           testMonobankToken,
	}
}

func lookup(environment map[string]string) config.LookupEnv {
	return func(name string) (string, bool) {
		value, ok := environment[name]
		return value, ok
	}
}
