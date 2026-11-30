package telegram

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

// contextHTTPClient preserves injected transport settings while bounding every
// request and disabling redirects from token-bearing Telegram URLs.
func contextHTTPClient(ctx context.Context, configured *http.Client, timeout time.Duration) *http.Client {
	if configured == nil {
		configured = &http.Client{}
	}
	transport := configured.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	return &http.Client{
		Transport: &contextTransport{ctx: ctx, base: transport},
		Jar:       configured.Jar,
		Timeout:   timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// contextTransport combines telebot's per-request cancellation with the root
// process context. The merged cancellation remains active until the response
// body closes, including while telebot reads long-polling responses.
type contextTransport struct {
	ctx  context.Context
	base http.RoundTripper
}

func (t *contextTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := t.ctx.Err(); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(request.Context())
	stopRootCancellation := context.AfterFunc(t.ctx, cancel)
	response, err := t.base.RoundTrip(request.Clone(ctx))
	if err != nil {
		stopRootCancellation()
		cancel()
		return response, err
	}
	if response == nil || response.Body == nil {
		stopRootCancellation()
		cancel()
		return nil, errors.New("telegram transport returned an empty response")
	}
	response.Body = &cancelOnClose{
		ReadCloser: response.Body,
		cancel: func() {
			stopRootCancellation()
			cancel()
		},
	}
	return response, nil
}

type cancelOnClose struct {
	io.ReadCloser
	cancel func()
}

func (b *cancelOnClose) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}
