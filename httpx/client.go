// Package httpx holds the HTTP client the services use to call other hosts, and one call of a JSON API: every client gets a time limit.
//
// It came from the AI service; a second service calling a JSON API needs the same Do and StatusError, not a copy of them. A request that fails is not repeated here: the repeating after DNS hiccups and broken connections (WithRetry, RetryingClient, httpx_retries_total) was removed in v0.25.0, since it had not repeated a single request in a month after the MTU fix of October 2026, and repeating a request whose connection broke can run it twice.
package httpx

import (
	"net/http"
	"time"
)

// NewClient is a client with the time limit timeout for a whole request, answer included, on the default transport.
func NewClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout}
}
