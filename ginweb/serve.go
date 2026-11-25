package ginweb

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/signal"
	"syscall"
	"time"
)

// ShutdownGrace is how long requests in flight may take to finish after SIGTERM. It fits the charts: terminationGracePeriodSeconds 30 minus the preStop pause of 5 s, so Kubernetes does not kill what is still answering.
const ShutdownGrace = 20 * time.Second

// NewServer is the http.Server a service runs in, with timeouts. gin's router.Run sets none: a client that sends its headers or body one byte a minute would hold a connection for ever. The write timeout leaves room for slow legitimate answers; a service's own request deadlines end work long before it.
func NewServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}

// ServeUntil serves until stop is done, then shuts the server down gracefully: no new connections, requests in flight answered (up to grace), idle keep-alive connections closed. Without it SIGTERM ended the process at once, and every request in flight or still routed to the old pod during a rollout came back to the portal as "connection refused" or a proxy's 502 (25.11.2026). It returns the server's own error if it could not serve, nil after a clean shutdown.
func ServeUntil(stop context.Context, server *http.Server, grace time.Duration) error {
	failed := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			failed <- err
		}
		close(failed)
	}()
	select {
	case err := <-failed:
		return err
	case <-stop.Done():
	}
	ctx, done := context.WithTimeout(context.Background(), grace)
	defer done()
	if err := server.Shutdown(ctx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	return <-failed
}

// Serve runs server until SIGTERM or SIGINT and then drains it within ShutdownGrace (ServeUntil). The usual main: `if err := ginweb.Serve(ginweb.NewServer(addr, router)); err != nil { log.Fatal(...) }`.
func Serve(server *http.Server) error {
	stop, release := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer release()
	return ServeUntil(stop, server, ShutdownGrace)
}
