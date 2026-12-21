package openai

import (
	"ard/internal/agent"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/openai/openai-go/v3"
)

const (
	defaultRetryableRetention = 5 * time.Second

	statusConnectionTimedOut = 522
	statusTimeoutOccurred    = 524
)

var (
	_ agent.RetryableModelError = (*RetryableError)(nil)
	_ error                     = (*RetryableError)(nil)

	retryableReasons = map[int]string{ //nolint: gochecknoglobals // is message map, not actual global state
		http.StatusRequestTimeout:      "request timeout",
		http.StatusTooEarly:            "too early",
		http.StatusInternalServerError: "internal server error",
		http.StatusBadGateway:          "bad gateway",
		http.StatusServiceUnavailable:  "service unavailable",
		http.StatusGatewayTimeout:      "gateway timeout",
		http.StatusInsufficientStorage: "insufficient storage",
		http.StatusTooManyRequests:     "too many requests",
		statusConnectionTimedOut:       "connection timed out",
		statusTimeoutOccurred:          "a timeout occurred",
	}

	ErrIsNotRetryable = errors.New("status code is not retryable")
)

type RetryableError struct {
	statusCode int
	reason     string
	url        string
	wrapped    error
}

func NewRetryableError(statusCode int, reason, url string, err error) *RetryableError {
	return &RetryableError{
		statusCode: statusCode,
		reason:     reason,
		url:        url,
		wrapped:    err,
	}
}

func (e *RetryableError) Retention() time.Duration { return defaultRetryableRetention }
func (e *RetryableError) Message() string          { return fmt.Sprintf("Provider say '%s'", e.reason) }
func (e *RetryableError) Unwrap() error            { return e.wrapped }
func (e *RetryableError) Error() string {
	return fmt.Sprintf("Provider send '%s' (%d) response. Url: %s", e.reason, e.statusCode, e.url)
}

func AsRetryableError(err error) (*RetryableError, bool) {
	apiErr, ok := errors.AsType[*openai.Error](err)
	if !ok {
		return nil, false
	}

	reason, found := retryableReasons[apiErr.StatusCode]
	if !found {
		return nil, false
	}

	retryable := NewRetryableError(apiErr.StatusCode, reason, requestURL(apiErr), apiErr)
	return retryable, true
}

func requestURL(err *openai.Error) string {
	if err.Request == nil || err.Request.URL == nil {
		return "unknown"
	}
	return err.Request.URL.String()
}
