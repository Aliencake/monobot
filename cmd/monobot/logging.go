package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

const redactedValue = "[REDACTED]"

// newLogger builds a JSON slog logger at the configured level. The redacting
// handler removes configured secrets and sensitive fields from every record
// before it reaches the JSON handler.
func newLogger(writer io.Writer, level slog.Level, secrets ...string) *slog.Logger {
	redactor := &redactor{secrets: filterSecrets(secrets)}
	jsonHandler := slog.NewJSONHandler(writer, &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: redactor.replaceAttr,
	})
	return slog.New(&redactingHandler{Handler: jsonHandler, redactor: redactor})
}

// redactingHandler redacts the record message; attribute redaction happens in
// the JSON handler's ReplaceAttr callback.
type redactingHandler struct {
	slog.Handler
	redactor *redactor
}

func (h *redactingHandler) Handle(ctx context.Context, record slog.Record) error {
	record.Message = h.redactor.redactText(record.Message)
	return h.Handler.Handle(ctx, record)
}

func (h *redactingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &redactingHandler{Handler: h.Handler.WithAttrs(attrs), redactor: h.redactor}
}

func (h *redactingHandler) WithGroup(name string) slog.Handler {
	return &redactingHandler{Handler: h.Handler.WithGroup(name), redactor: h.redactor}
}

type redactor struct {
	secrets []string
}

// replaceAttr runs for each non-group attribute; group members are visited
// individually by the JSON handler.
func (r *redactor) replaceAttr(_ []string, attr slog.Attr) slog.Attr {
	if sensitiveKey(attr.Key) {
		return slog.String(attr.Key, redactedValue)
	}
	attr.Value = r.redactValue(attr.Value)
	return attr
}

func (r *redactor) redactValue(value slog.Value) slog.Value {
	if value.Kind() == slog.KindString {
		return slog.StringValue(r.redactText(value.String()))
	}
	if value.Kind() == slog.KindAny {
		return slog.AnyValue(r.redactAny(value.Any()))
	}
	return value
}

func (r *redactor) redactAny(value any) any {
	switch typed := value.(type) {
	case string:
		return r.redactText(typed)
	case error:
		return r.redactText(typed.Error())
	case map[string]any:
		redacted := make(map[string]any, len(typed))
		for key, nested := range typed {
			if sensitiveKey(key) {
				redacted[key] = redactedValue
			} else {
				redacted[key] = r.redactAny(nested)
			}
		}
		return redacted
	case map[string]string:
		redacted := make(map[string]string, len(typed))
		for key, nested := range typed {
			if sensitiveKey(key) {
				redacted[key] = redactedValue
			} else {
				redacted[key] = r.redactText(nested)
			}
		}
		return redacted
	case fmt.Stringer:
		return r.redactText(typed.String())
	}

	original := fmt.Sprint(value)
	if redacted := r.redactText(original); redacted != original {
		return redacted
	}
	return value
}

func (r *redactor) redactText(text string) string {
	for _, secret := range r.secrets {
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
