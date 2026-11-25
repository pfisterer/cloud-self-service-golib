package ginweb

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

// A request in flight when the stop signal comes is still answered; the server then ends without error and takes no new connections.
func TestServeUntilDrains(t *testing.T) {
	addr := freeAddr(t)
	started := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
		w.Write([]byte("done"))
	})
	server := NewServer(addr, handler)
	stop, signal := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- ServeUntil(stop, server, 5*time.Second) }()

	var resp *http.Response
	var err error
	got := make(chan error, 1)
	go func() {
		for i := 0; i < 50; i++ {
			if resp, err = http.Get("http://" + addr + "/"); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		got <- err
	}()
	<-started
	signal()
	if err := <-got; err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("request in flight was not answered: %v", err)
	}
	if err := <-served; err != nil {
		t.Fatalf("ServeUntil: %v", err)
	}
	if _, err := http.Get("http://" + addr + "/"); err == nil {
		t.Fatal("the server still takes connections after the shutdown")
	}
}

// A server that cannot listen returns its error at once instead of waiting for the stop signal.
func TestServeUntilReturnsListenError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	done := make(chan error, 1)
	go func() {
		done <- ServeUntil(context.Background(), NewServer(ln.Addr().String(), http.NotFoundHandler()), time.Second)
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected the listen error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ServeUntil did not return the listen error")
	}
}

// NewServer sets timeouts, which router.Run does not.
func TestNewServerHasTimeouts(t *testing.T) {
	s := NewServer(":0", http.NotFoundHandler())
	if s.ReadHeaderTimeout == 0 || s.ReadTimeout == 0 || s.WriteTimeout == 0 || s.IdleTimeout == 0 {
		t.Fatalf("missing timeouts: %+v", s)
	}
}
