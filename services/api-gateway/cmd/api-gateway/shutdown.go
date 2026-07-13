package main

import (
	"context"
	"net/http"
	"time"
)

const (
	publicShutdownTimeout     = 15 * time.Second
	managementShutdownTimeout = 2 * time.Second
)

func shutdownHTTPServer(server *http.Server, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	return server.Shutdown(ctx)
}
