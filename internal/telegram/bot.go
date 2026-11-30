package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	tele "gopkg.in/telebot.v3"
)

const (
	// DefaultBaseURL is the official Telegram Bot API origin.
	DefaultBaseURL = "https://api.telegram.org"

	defaultRequestTimeout = 15 * time.Second
	maximumPollTimeout    = 10 * time.Second
	handlerContextKey     = "monobot-root-context"
)

// Options contains Telegram transport dependencies. BaseURL and HTTPClient are
// injectable for local verification; production uses DefaultBaseURL.
type Options struct {
	BaseURL        string
	HTTPClient     *http.Client
	Token          string
	AllowedUserID  int64
	RequestTimeout time.Duration
	Logger         *slog.Logger
}

// Bot owns one telebot long-polling lifecycle. Handlers run synchronously so
// Run cannot finish while an authorized financial operation is still active.
type Bot struct {
	api       *tele.Bot
	ctx       context.Context
	processed chan struct{}
}

// New validates the bot with Telegram's getMe method. The supplied context is
// retained for polling, Telegram HTTP requests, and every future handler.
func New(ctx context.Context, options Options) (*Bot, error) {
	if ctx == nil {
		return nil, errors.New("telegram context is required")
	}
	if strings.TrimSpace(options.Token) == "" || strings.IndexFunc(options.Token, unicode.IsSpace) >= 0 {
		return nil, errors.New("telegram bot token is required and must not contain whitespace")
	}
	if options.AllowedUserID <= 0 {
		return nil, errors.New("telegram allowed user ID must be positive")
	}
	if options.RequestTimeout < 0 {
		return nil, errors.New("telegram request timeout must not be negative")
	}
	requestTimeout := options.RequestTimeout
	if requestTimeout == 0 {
		requestTimeout = defaultRequestTimeout
	}

	baseURL, err := normalizeBaseURL(options.BaseURL)
	if err != nil {
		return nil, err
	}

	processed := make(chan struct{})
	poller := &longPoller{
		ctx:        ctx,
		timeout:    pollTimeout(requestTimeout),
		retryDelay: time.Second,
		logger:     options.Logger,
		processed:  processed,
	}
	api, err := tele.NewBot(tele.Settings{
		URL:         baseURL,
		Token:       options.Token,
		Poller:      poller,
		Synchronous: true,
		Client:      contextHTTPClient(ctx, options.HTTPClient, requestTimeout),
		OnError: func(err error, _ tele.Context) {
			if options.Logger != nil && ctx.Err() == nil {
				options.Logger.Error("telegram handler failed", "error", safeError("handler", err))
			}
		},
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, safeError("initialization", ctx.Err())
		}
		return nil, safeError("initialization", err)
	}
	if api.Me == nil {
		return nil, errors.New("telegram initialization returned an empty bot identity")
	}

	api.Use(func(next tele.HandlerFunc) tele.HandlerFunc {
		return func(c tele.Context) error {
			c.Set(handlerContextKey, ctx)
			return next(c)
		}
	})
	api.Use(authorize(options.AllowedUserID))
	return &Bot{api: api, ctx: ctx, processed: processed}, nil
}

// Handle registers a telebot handler behind root-context and authorization
// middleware.
func (b *Bot) Handle(endpoint any, handler tele.HandlerFunc) {
	b.api.Handle(endpoint, handler)
}

// Run polls until the context supplied to New is canceled. Each update is
// processed synchronously before the poller may acknowledge it through the
// next getUpdates offset. Cancellation signals the active handler and waits for
// it to return; an interrupted update remains unacknowledged for redelivery.
func (b *Bot) Run() error {
	if b.ctx.Err() != nil {
		return nil
	}

	updates := make(chan tele.Update)
	stop := make(chan struct{})
	pollerDone := make(chan struct{})
	go func() {
		b.api.Poller.Poll(b.api, updates, stop)
		close(pollerDone)
	}()
	defer func() {
		close(stop)
		<-pollerDone
	}()

	for {
		select {
		case <-b.ctx.Done():
			return nil
		case <-pollerDone:
			if b.ctx.Err() != nil {
				return nil
			}
			return errors.New("telegram polling stopped unexpectedly")
		case update := <-updates:
			b.api.ProcessUpdate(update)
			if b.ctx.Err() != nil {
				return nil
			}
			select {
			case b.processed <- struct{}{}:
			case <-b.ctx.Done():
				return nil
			case <-pollerDone:
				return errors.New("telegram polling stopped unexpectedly")
			}
		}
	}
}

// HandlerContext returns the root cancellation context attached by transport
// middleware. Financial handlers must not run when this lookup fails.
func HandlerContext(c tele.Context) (context.Context, bool) {
	if c == nil {
		return nil, false
	}
	ctx, ok := c.Get(handlerContextKey).(context.Context)
	return ctx, ok && ctx != nil
}

func normalizeBaseURL(configured string) (string, error) {
	if configured == "" {
		configured = DefaultBaseURL
	}
	parsed, err := url.Parse(configured)
	if err != nil || parsed.Host == "" || parsed.Opaque != "" ||
		(parsed.Scheme != "https" && parsed.Scheme != "http") ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("telegram base URL must be an absolute HTTP(S) URL without credentials, query, or fragment")
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

func pollTimeout(requestTimeout time.Duration) time.Duration {
	// Leave at least one second of the client timeout for network overhead.
	// Very short injected timeouts degenerate to throttled short polling rather
	// than making the HTTP deadline shorter than Telegram's server-side wait.
	if requestTimeout <= time.Second {
		return 0
	}
	timeout := requestTimeout - time.Second
	if timeout > maximumPollTimeout {
		timeout = maximumPollTimeout
	}
	return timeout
}

// safeError deliberately drops telebot errors: transport errors can contain a
// token-bearing URL, and API errors can contain uncontrolled response text.
func safeError(operation string, err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("telegram %s: %w", operation, context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("telegram %s: %w", operation, context.DeadlineExceeded)
	default:
		return fmt.Errorf("telegram %s failed", operation)
	}
}
