package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"time"

	tele "gopkg.in/telebot.v3"
)

// longPoller is the stop-aware equivalent of telebot.LongPoller. Update
// delivery and processing acknowledgment select on stop, preventing shutdown
// deadlocks and preventing unprocessed updates from being confirmed to Telegram.
type longPoller struct {
	ctx        context.Context
	timeout    time.Duration
	retryDelay time.Duration
	logger     *slog.Logger
	processed  <-chan struct{}
}

func (p *longPoller) Poll(bot *tele.Bot, destination chan tele.Update, stop chan struct{}) {
	offset := 0
	for {
		if p.stopped(stop) {
			return
		}

		updates, err := p.getUpdates(bot, offset)
		if err != nil {
			if p.stopped(stop) {
				return
			}
			if p.logger != nil {
				p.logger.Error("telegram update polling failed", "error", safeError("update polling", err))
			}
			if !p.wait(stop, pollingRetryDelay(err, p.retryDelay)) {
				return
			}
			continue
		}

		for _, update := range updates {
			select {
			case <-stop:
				return
			case <-p.ctx.Done():
				return
			case destination <- update:
			}
			select {
			case <-stop:
				return
			case <-p.ctx.Done():
				return
			case <-p.processed:
				offset = update.ID + 1
			}
		}

		// Telegram returns immediately when timeout rounds down to zero. Avoid
		// a hot loop for unusually short configured HTTP timeouts.
		if p.timeout < time.Second && !p.wait(stop, time.Second) {
			return
		}
	}
}

func (p *longPoller) getUpdates(bot *tele.Bot, offset int) ([]tele.Update, error) {
	allowedUpdates, err := json.Marshal([]string{"message", "callback_query"})
	if err != nil {
		return nil, fmt.Errorf("encode allowed updates: %w", err)
	}
	data, err := bot.Raw("getUpdates", map[string]string{
		"offset":          strconv.Itoa(offset),
		"timeout":         strconv.Itoa(int(p.timeout / time.Second)),
		"allowed_updates": string(allowedUpdates),
	})
	if err != nil {
		return nil, err
	}

	var response struct {
		Result []tele.Update `json:"result"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("decode update response: %w", err)
	}
	return response.Result, nil
}

func pollingRetryDelay(err error, fallback time.Duration) time.Duration {
	var floodError tele.FloodError
	if !errors.As(err, &floodError) || floodError.RetryAfter <= 0 {
		return fallback
	}
	seconds := int64(floodError.RetryAfter)
	if seconds > int64(math.MaxInt64)/int64(time.Second) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(seconds) * time.Second
}

func (p *longPoller) stopped(stop chan struct{}) bool {
	select {
	case <-stop:
		return true
	case <-p.ctx.Done():
		return true
	default:
		return false
	}
}

func (p *longPoller) wait(stop chan struct{}, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-stop:
		return false
	case <-p.ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
