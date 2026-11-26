package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/sirupsen/logrus"
)

const redactedValue = "[REDACTED]"

func newLogger(writer io.Writer, level logrus.Level, secrets ...string) *logrus.Logger {
	logger := logrus.New()
	logger.SetOutput(writer)
	logger.SetLevel(level)
	logger.SetFormatter(&logrus.JSONFormatter{})
	logger.AddHook(&redactingHook{secrets: filterSecrets(secrets)})
	return logger
}

type redactingHook struct {
	secrets []string
}

func (h *redactingHook) Levels() []logrus.Level {
	return logrus.AllLevels
}

func (h *redactingHook) Fire(entry *logrus.Entry) error {
	entry.Message = h.redactText(entry.Message)
	for key, value := range entry.Data {
		entry.Data[key] = h.redactField(key, value)
	}
	return nil
}

func (h *redactingHook) redactField(key string, value any) any {
	if sensitiveKey(key) {
		return redactedValue
	}

	switch typed := value.(type) {
	case string:
		return h.redactText(typed)
	case error:
		return h.redactText(typed.Error())
	case logrus.Fields:
		return h.redactFields(typed)
	case map[string]any:
		return h.redactFields(logrus.Fields(typed))
	case map[string]string:
		redacted := make(map[string]string, len(typed))
		for nestedKey, nestedValue := range typed {
			if sensitiveKey(nestedKey) {
				redacted[nestedKey] = redactedValue
			} else {
				redacted[nestedKey] = h.redactText(nestedValue)
			}
		}
		return redacted
	}

	original := fmt.Sprint(value)
	redacted := h.redactText(original)
	if redacted != original {
		return redacted
	}
	return value
}

func (h *redactingHook) redactFields(fields logrus.Fields) logrus.Fields {
	redacted := make(logrus.Fields, len(fields))
	for key, value := range fields {
		redacted[key] = h.redactField(key, value)
	}
	return redacted
}

func (h *redactingHook) redactText(text string) string {
	for _, secret := range h.secrets {
		text = strings.ReplaceAll(text, secret, redactedValue)
	}
	return text
}

func filterSecrets(secrets []string) []string {
	filtered := make([]string, 0, len(secrets))
	seen := make(map[string]struct{}, len(secrets))
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		if _, ok := seen[secret]; ok {
			continue
		}
		seen[secret] = struct{}{}
		filtered = append(filtered, secret)
	}
	return filtered
}

func sensitiveKey(key string) bool {
	normalized := strings.NewReplacer("_", "", "-", "", ".", "").Replace(strings.ToLower(key))
	for _, fragment := range []string{
		"token",
		"secret",
		"password",
		"authorization",
		"credential",
		"apikey",
		"accountid",
		"iban",
		"cookie",
	} {
		if strings.Contains(normalized, fragment) {
			return true
		}
	}
	return normalized == "pan" || strings.HasSuffix(normalized, "cardpan") || strings.HasSuffix(normalized, "maskedpan")
}
