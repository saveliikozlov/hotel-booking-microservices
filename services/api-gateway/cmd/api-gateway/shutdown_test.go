package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestShutdownHTTPServerWaitsForInFlightRequest(t *testing.T) {
	server, url, requestStarted, releaseRequest := startBlockingServer(t)
	responseDone := make(chan error, 1)
	go func() {
		response, err := (&http.Client{Timeout: time.Second}).Get(url)
		if err == nil {
			if response.StatusCode != http.StatusNoContent {
				err = fmt.Errorf("status = %d, want %d", response.StatusCode, http.StatusNoContent)
			}
			if closeErr := response.Body.Close(); err == nil && closeErr != nil {
				err = fmt.Errorf("close response body: %w", closeErr)
			}
		}
		responseDone <- err
	}()

	<-requestStarted
	shutdownDone := make(chan error, 1)
	go func() {
		shutdownDone <- shutdownHTTPServer(server, time.Second)
	}()

	select {
	case err := <-shutdownDone:
		t.Fatalf("shutdown returned before the in-flight request completed: %v", err)
	case <-time.After(25 * time.Millisecond):
	}

	close(releaseRequest)
	if err := <-responseDone; err != nil {
		t.Fatalf("in-flight request: %v", err)
	}
	if err := <-shutdownDone; err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestShutdownHTTPServerReturnsWhenRequestExceedsTimeout(t *testing.T) {
	server, url, requestStarted, releaseRequest := startBlockingServer(t)
	responseDone := make(chan error, 1)
	go func() {
		response, err := (&http.Client{Timeout: time.Second}).Get(url)
		if err == nil {
			if closeErr := response.Body.Close(); closeErr != nil {
				err = fmt.Errorf("close response body: %w", closeErr)
			}
		}
		responseDone <- err
	}()

	<-requestStarted
	err := shutdownHTTPServer(server, 25*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("shutdown error = %v, want context deadline exceeded", err)
	}

	close(releaseRequest)
	if err := <-responseDone; err != nil {
		t.Fatalf("request cleanup: %v", err)
	}
}

func startBlockingServer(t *testing.T) (*http.Server, string, <-chan struct{}, chan<- struct{}) {
	t.Helper()

	requestStarted := make(chan struct{})
	releaseRequest := make(chan struct{})
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(requestStarted)
			<-releaseRequest
			w.WriteHeader(http.StatusNoContent)
		}),
		ReadHeaderTimeout: time.Second,
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })

	go func() {
		_ = server.Serve(listener)
	}()

	return server, "http://" + listener.Addr().String(), requestStarted, releaseRequest
}
