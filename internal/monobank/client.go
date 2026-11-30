package monobank

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the official Monobank API origin.
	DefaultBaseURL = "https://api.monobank.ua"

	defaultRequestTimeout = 15 * time.Second
	defaultMaxAttempts    = 3
	defaultInitialBackoff = time.Second
	defaultMaxBackoff     = time.Minute
	maxResponseBodyBytes  = 16 << 20
)

var errResponseTooLarge = errors.New("monobank response exceeds the size limit")

// Options contains client dependencies and retry policy. Zero values select
// production defaults; negative durations and attempt counts are invalid.
type Options struct {
	BaseURL        string
	HTTPClient     *http.Client
	Token          string
	Clock          Clock
	Limiter        Limiter
	RequestTimeout time.Duration
	MaxAttempts    int
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
}

// Client is safe for concurrent use. Its default limiter is shared by every
// method on this instance, including all retry attempts.
type Client struct {
	baseURL        *url.URL
	httpClient     *http.Client
	token          string
	clock          Clock
	limiter        Limiter
	requestTimeout time.Duration
	maxAttempts    int
	initialBackoff time.Duration
	maxBackoff     time.Duration
}

// StatusError reports an HTTP status without retaining a response body, URL,
// account identifier, or authentication header.
type StatusError struct {
	Operation  string
	StatusCode int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("monobank %s: unexpected HTTP status %d", e.Operation, e.StatusCode)
}

// NewClient validates dependencies without making a network request.
func NewClient(options Options) (*Client, error) {
	if strings.TrimSpace(options.Token) == "" {
		return nil, errors.New("monobank token is required")
	}
	if options.RequestTimeout < 0 || options.InitialBackoff < 0 || options.MaxBackoff < 0 {
		return nil, errors.New("monobank durations must not be negative")
	}
	if options.MaxAttempts < 0 {
		return nil, errors.New("monobank maximum attempts must not be negative")
	}

	baseURL := options.BaseURL
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	parsedURL, err := url.Parse(baseURL)
	if err != nil || parsedURL.Host == "" || parsedURL.Opaque != "" ||
		(parsedURL.Scheme != "https" && parsedURL.Scheme != "http") ||
		parsedURL.User != nil || parsedURL.RawQuery != "" || parsedURL.Fragment != "" {
		return nil, errors.New("monobank base URL must be an absolute HTTP(S) URL without credentials, query, or fragment")
	}

	httpClient := options.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	// Redirects would create additional requests without another limiter slot
	// and could forward X-Token to a different origin. Preserve the injected
	// transport settings but always return the redirect response itself.
	httpClient = &http.Client{
		Transport: httpClient.Transport,
		Jar:       httpClient.Jar,
		Timeout:   httpClient.Timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	clock := options.Clock
	if clock == nil {
		clock = systemClock{}
	}
	limiter := options.Limiter
	if limiter == nil {
		limiter = NewRateLimiter(clock)
	}
	requestTimeout := options.RequestTimeout
	if requestTimeout == 0 {
		requestTimeout = defaultRequestTimeout
	}
	maxAttempts := options.MaxAttempts
	if maxAttempts == 0 {
		maxAttempts = defaultMaxAttempts
	}
	initialBackoff := options.InitialBackoff
	if initialBackoff == 0 {
		initialBackoff = defaultInitialBackoff
	}
	maxBackoff := options.MaxBackoff
	if maxBackoff == 0 {
		maxBackoff = defaultMaxBackoff
	}
	if initialBackoff > maxBackoff {
		return nil, errors.New("monobank initial backoff must not exceed maximum backoff")
	}

	return &Client{
		baseURL:        parsedURL,
		httpClient:     httpClient,
		token:          options.Token,
		clock:          clock,
		limiter:        limiter,
		requestTimeout: requestTimeout,
		maxAttempts:    maxAttempts,
		initialBackoff: initialBackoff,
		maxBackoff:     maxBackoff,
	}, nil
}

// ClientInfo fetches current accounts, jars, and managed clients.
func (c *Client) ClientInfo(ctx context.Context) (ClientInfo, error) {
	var info ClientInfo
	endpoint, err := c.endpoint("/personal/client-info")
	if err != nil {
		return ClientInfo{}, err
	}
	if err := c.get(ctx, "client-info", endpoint, &info); err != nil {
		return ClientInfo{}, err
	}
	return info, nil
}

// Statement fetches the internal half-open range [fromUnix, toUnix). The API's
// inclusive final second is derived only here, at the transport boundary.
func (c *Client) Statement(ctx context.Context, accountID string, fromUnix, toUnix int64) ([]StatementItem, error) {
	if accountID == "" {
		return nil, errors.New("monobank statement account ID is required")
	}
	if fromUnix >= toUnix {
		return nil, errors.New("monobank statement range must satisfy from < to")
	}

	path := "/personal/statement/" + url.PathEscape(accountID) + "/" +
		strconv.FormatInt(fromUnix, 10) + "/" + strconv.FormatInt(toUnix-1, 10)
	endpoint, err := c.endpoint(path)
	if err != nil {
		return nil, err
	}
	var items []StatementItem
	if err := c.get(ctx, "statement", endpoint, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (c *Client) endpoint(escapedAPIPath string) (string, error) {
	escapedPath := strings.TrimSuffix(c.baseURL.EscapedPath(), "/") + escapedAPIPath
	decodedPath, err := url.PathUnescape(escapedPath)
	if err != nil {
		return "", errors.New("monobank API path could not be encoded")
	}
	endpoint := *c.baseURL
	endpoint.Path = decodedPath
	endpoint.RawPath = escapedPath
	return endpoint.String(), nil
}

type attemptResult struct {
	body          []byte
	statusCode    int
	retryAfter    time.Duration
	hasRetryAfter bool
	err           error
	retryable     bool
}

func (c *Client) get(ctx context.Context, operation, endpoint string, destination any) error {
	for attempt := 1; attempt <= c.maxAttempts; attempt++ {
		result := c.doAttempt(ctx, operation, endpoint)
		if result.err != nil {
			if !result.retryable {
				return result.err
			}
			retry, err := c.waitForRetry(ctx, operation, attempt, result)
			if err != nil {
				return err
			}
			if !retry {
				return result.err
			}
			continue
		}

		if result.statusCode != http.StatusOK {
			statusError := &StatusError{Operation: operation, StatusCode: result.statusCode}
			if !retryableStatus(result.statusCode) {
				return statusError
			}
			retry, err := c.waitForRetry(ctx, operation, attempt, result)
			if err != nil {
				return err
			}
			if !retry {
				return statusError
			}
			continue
		}

		if bytes.Equal(bytes.TrimSpace(result.body), []byte("null")) {
			return fmt.Errorf("monobank %s: malformed JSON response", operation)
		}
		if err := json.Unmarshal(result.body, destination); err != nil {
			return fmt.Errorf("monobank %s: malformed JSON response", operation)
		}
		return nil
	}
	return fmt.Errorf("monobank %s: retry policy exhausted", operation)
}

func (c *Client) doAttempt(ctx context.Context, operation, endpoint string) attemptResult {
	if err := c.limiter.Wait(ctx); err != nil {
		return attemptResult{err: sanitizedContextError(ctx, operation, "rate-limit wait")}
	}

	attemptCtx, cancel := context.WithTimeout(ctx, c.requestTimeout)
	request, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		cancel()
		return attemptResult{err: fmt.Errorf("monobank %s: construct request", operation)}
	}
	request.Header.Set("X-Token", c.token)

	response, err := c.httpClient.Do(request)
	if err != nil {
		err := requestFailure(ctx, attemptCtx, operation)
		cancel()
		// GET requests are safe to retry while the caller's context remains
		// active, including when this attempt reached its own timeout.
		return attemptResult{err: err, retryable: ctx.Err() == nil}
	}
	if response == nil {
		cancel()
		return attemptResult{err: fmt.Errorf("monobank %s: empty HTTP response", operation), retryable: true}
	}

	if response.StatusCode != http.StatusOK {
		result := attemptResult{statusCode: response.StatusCode}
		result.retryAfter, result.hasRetryAfter = parseRetryAfter(response.Header.Get("Retry-After"), c.clock.Now())
		_ = response.Body.Close()
		cancel()
		return result
	}

	body, err := readBoundedBody(response.Body)
	_ = response.Body.Close()
	if err != nil {
		failure := requestFailure(ctx, attemptCtx, operation)
		cancel()
		if errors.Is(failure, context.Canceled) ||
			(errors.Is(failure, context.DeadlineExceeded) && ctx.Err() != nil) {
			return attemptResult{err: failure}
		}
		if errors.Is(failure, context.DeadlineExceeded) {
			return attemptResult{err: failure, retryable: true}
		}
		if errors.Is(err, errResponseTooLarge) {
			return attemptResult{err: fmt.Errorf("monobank %s: response exceeds size limit", operation)}
		}
		return attemptResult{err: fmt.Errorf("monobank %s: read response", operation), retryable: true}
	}
	cancel()
	return attemptResult{body: body, statusCode: response.StatusCode}
}

func readBoundedBody(body io.Reader) ([]byte, error) {
	limited := io.LimitReader(body, maxResponseBodyBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponseBodyBytes {
		return nil, errResponseTooLarge
	}
	return data, nil
}

func requestFailure(ctx, attemptCtx context.Context, operation string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("monobank %s: %w", operation, err)
	}
	if errors.Is(attemptCtx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("monobank %s: %w", operation, context.DeadlineExceeded)
	}
	return fmt.Errorf("monobank %s: request failed", operation)
}

func sanitizedContextError(ctx context.Context, operation, action string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("monobank %s %s: %w", operation, action, err)
	}
	return fmt.Errorf("monobank %s %s failed", operation, action)
}

func retryableStatus(statusCode int) bool {
	switch statusCode {
	case http.StatusRequestTimeout, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func (c *Client) waitForRetry(ctx context.Context, operation string, attempt int, result attemptResult) (bool, error) {
	if attempt >= c.maxAttempts {
		return false, nil
	}
	delay, allowed := c.retryDelay(attempt, result.retryAfter, result.hasRetryAfter)
	if !allowed {
		return false, nil
	}
	if err := c.clock.Sleep(ctx, delay); err != nil {
		return false, sanitizedContextError(ctx, operation, "retry wait")
	}
	return true, nil
}

func (c *Client) retryDelay(attempt int, retryAfter time.Duration, hasRetryAfter bool) (time.Duration, bool) {
	delay := c.initialBackoff
	for step := 1; step < attempt && delay < c.maxBackoff; step++ {
		if delay > c.maxBackoff/2 {
			delay = c.maxBackoff
			break
		}
		delay *= 2
	}
	if delay > c.maxBackoff {
		delay = c.maxBackoff
	}

	// Full jitter is replaced by a [50%, 100%) range to avoid synchronized
	// retries without reducing the delay to an ineffective near-zero value.
	delay = delay/2 + time.Duration(rand.Float64()*float64(delay-delay/2))
	if hasRetryAfter {
		if retryAfter > c.maxBackoff {
			return 0, false
		}
		if retryAfter > delay {
			delay = retryAfter
		}
	}
	return delay, true
}

func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if asciiDigits(value) {
		seconds, err := strconv.ParseUint(value, 10, 64)
		if err != nil || seconds > uint64(math.MaxInt64)/uint64(time.Second) {
			// An overflowing decimal delay is present and necessarily above any
			// representable client cap, not an absent header.
			return time.Duration(math.MaxInt64), true
		}
		return time.Duration(seconds) * time.Second, true
	}
	when, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}
	delay := when.Sub(now)
	if delay < 0 {
		delay = 0
	}
	return delay, true
}

func asciiDigits(value string) bool {
	for index := 0; index < len(value); index++ {
		if value[index] < '0' || value[index] > '9' {
			return false
		}
	}
	return true
}
