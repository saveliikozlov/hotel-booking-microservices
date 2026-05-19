package httpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"booking/services/booking/internal/app"

	"github.com/google/uuid"
)

type HTTPHotelClient struct {
	baseURL string
	client  *http.Client
}

type HTTPGuestClient struct {
	baseURL string
	client  *http.Client
}

func NewHTTPHotelClient(baseURL string) *HTTPHotelClient {
	return &HTTPHotelClient{baseURL: strings.TrimRight(baseURL, "/"), client: &http.Client{Timeout: 5 * time.Second}}
}

func NewHTTPGuestClient(baseURL string) *HTTPGuestClient {
	return &HTTPGuestClient{baseURL: strings.TrimRight(baseURL, "/"), client: &http.Client{Timeout: 5 * time.Second}}
}

func (c *HTTPHotelClient) GetRoom(ctx context.Context, id uuid.UUID) (app.RoomDetails, error) {
	resp, err := doWithRetry(ctx, c.client, http.MethodGet, c.baseURL+"/api/rooms/"+id.String())
	if err != nil {
		return app.RoomDetails{}, err
	}
	defer func() {
		if err := closeResponseBody(resp.Body); err != nil {
			slog.Warn("close hotel service response body", "error", err)
		}
	}()
	if resp.StatusCode == http.StatusNotFound {
		return app.RoomDetails{}, app.ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return app.RoomDetails{}, fmt.Errorf("hotel service returned %d", resp.StatusCode)
	}
	var room app.RoomDetails
	return room, json.NewDecoder(resp.Body).Decode(&room)
}

func (c *HTTPGuestClient) GuestExists(ctx context.Context, id uuid.UUID) (bool, error) {
	resp, err := doWithRetry(ctx, c.client, http.MethodGet, c.baseURL+"/api/guests/"+id.String())
	if err != nil {
		return false, err
	}
	defer func() {
		if err := closeResponseBody(resp.Body); err != nil {
			slog.Warn("close guest service response body", "error", err)
		}
	}()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("guest service returned %d", resp.StatusCode)
	}
	return true, nil
}

// doWithRetry issues a GET with up to 3 attempts and exponential backoff on
// network errors and 5xx responses. Only safe for idempotent requests.
func doWithRetry(ctx context.Context, client *http.Client, method, url string) (*http.Response, error) {
	const maxAttempts = 3
	backoff := 100 * time.Millisecond

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, url, nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err == nil && resp.StatusCode < 500 {
			return resp, nil
		}
		if resp != nil {
			lastErr = fmt.Errorf("%s %s returned %d", method, url, resp.StatusCode)
			if err := drainAndCloseResponseBody(resp.Body); err != nil {
				slog.Warn("drain and close downstream response body", "url", url, "error", err)
			}
		} else {
			lastErr = err
		}
		if attempt == maxAttempts {
			break
		}
		slog.Warn("downstream call failed, retrying", "url", url, "attempt", attempt, "error", lastErr)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
	}
	return nil, lastErr
}

func closeResponseBody(body io.Closer) error {
	return body.Close()
}

func drainAndCloseResponseBody(body io.ReadCloser) error {
	if _, err := io.Copy(io.Discard, body); err != nil {
		if closeErr := body.Close(); closeErr != nil {
			slog.Warn("close response body after drain failure", "error", closeErr)
		}
		return err
	}
	return body.Close()
}
