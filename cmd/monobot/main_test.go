package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"monobot/internal/config"
)

func TestRunStopsOnCancellation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var output bytes.Buffer
	exitCode := run(ctx, nil, testLookup(validTestEnvironment()), &output)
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

func TestRunMigrateOnlyFailsClosedBeforeDatabaseWork(t *testing.T) {
	t.Parallel()

	environment := validTestEnvironment()
	databasePath := filepath.Join(t.TempDir(), "monobot.db")
	environment["DATABASE_PATH"] = databasePath

	var output bytes.Buffer
	exitCode := run(context.Background(), []string{"-migrate-only"}, testLookup(environment), &output)
	if exitCode != exitFailure {
		t.Fatalf("run() exit code = %d, want %d", exitCode, exitFailure)
	}
	if _, err := os.Stat(databasePath); !os.IsNotExist(err) {
		t.Errorf("migration placeholder touched the database path; stat error = %v", err)
	}
	if !strings.Contains(output.String(), "schema approval") {
		t.Errorf("output does not explain why migration is unavailable: %s", output.String())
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
