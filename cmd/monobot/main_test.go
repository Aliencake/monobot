package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"monobot/internal/config"
	"monobot/internal/storage"
)

func TestRunStopsOnCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	environment := validTestEnvironment()
	environment["DATABASE_PATH"] = filepath.Join(t.TempDir(), "monobot.db")
	output := &cancelOnMessageWriter{
		message: "process skeleton started",
		cancel:  cancel,
	}

	exitCode := run(ctx, nil, testLookup(environment), output)
	if exitCode != exitSuccess {
		t.Fatalf("run() exit code = %d, want %d; output: %s", exitCode, exitSuccess, output.String())
	}
	for _, message := range []string{"process skeleton started", "stopped after cancellation"} {
		if !strings.Contains(output.String(), message) {
			t.Errorf("output does not contain %q: %s", message, output.String())
		}
	}
}

func TestRunRejectsInvalidConfigurationWithoutLeakingSecrets(t *testing.T) {
	t.Parallel()

	environment := validTestEnvironment()
	environment["TELEGRAM_ALLOWED_USER_ID"] = "invalid"

	var output bytes.Buffer
	exitCode := run(context.Background(), nil, testLookup(environment), &output)
	if exitCode != exitFailure {
		t.Fatalf("run() exit code = %d, want %d", exitCode, exitFailure)
	}
	for _, secret := range []string{environment["TELEGRAM_BOT_TOKEN"], environment["MONOBANK_TOKEN"]} {
		if strings.Contains(output.String(), secret) {
			t.Errorf("output contains a secret: %s", output.String())
		}
	}
	if !strings.Contains(output.String(), "TELEGRAM_ALLOWED_USER_ID") {
		t.Errorf("output does not identify the invalid setting: %s", output.String())
	}
}

func TestRunMigrateOnlyInitializesDatabase(t *testing.T) {
	t.Parallel()

	environment := validTestEnvironment()
	databasePath := filepath.Join(t.TempDir(), "monobot.db")
	environment["DATABASE_PATH"] = databasePath

	var output bytes.Buffer
	exitCode := run(context.Background(), []string{"-migrate-only"}, testLookup(environment), &output)
	if exitCode != exitSuccess {
		t.Fatalf("run() exit code = %d, want %d; output: %s", exitCode, exitSuccess, output.String())
	}
	if _, err := os.Stat(databasePath); err != nil {
		t.Fatalf("migration did not create the database: %v", err)
	}
	if !strings.Contains(output.String(), "migration completed") {
		t.Errorf("output does not confirm migration: %s", output.String())
	}

	database, err := storage.Open(context.Background(), databasePath)
	if err != nil {
		t.Fatalf("open migrated database: %v", err)
	}
	defer func() {
		if err := database.Close(); err != nil {
			t.Errorf("close migrated database: %v", err)
		}
	}()
	if _, err := database.ListAccounts(context.Background()); err != nil {
		t.Errorf("query migrated accounts table: %v", err)
	}
}

func TestRunRejectsInvalidArguments(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	exitCode := run(context.Background(), []string{"unexpected"}, testLookup(validTestEnvironment()), &output)
	if exitCode != exitUsage {
		t.Fatalf("run() exit code = %d, want %d", exitCode, exitUsage)
	}
}

type cancelOnMessageWriter struct {
	bytes.Buffer
	message string
	cancel  context.CancelFunc
}

func (w *cancelOnMessageWriter) Write(p []byte) (int, error) {
	n, err := w.Buffer.Write(p)
	if strings.Contains(w.String(), w.message) {
		w.cancel()
	}
	return n, err
}

func validTestEnvironment() map[string]string {
	return map[string]string{
		"TELEGRAM_BOT_TOKEN":       "telegram-test-secret",
		"TELEGRAM_ALLOWED_USER_ID": "123456789",
		"MONOBANK_TOKEN":           "monobank-test-secret",
	}
}

func testLookup(environment map[string]string) config.LookupEnv {
	return func(name string) (string, bool) {
		value, ok := environment[name]
		return value, ok
	}
}
