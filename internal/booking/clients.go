package booking

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

type HotelClient interface {
	GetRoom(ctx context.Context, id uuid.UUID) (RoomDetails, error)
}

type GuestClient interface {
	GuestExists(ctx context.Context, id uuid.UUID) (bool, error)
}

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

func (c *HTTPHotelClient) GetRoom(ctx context.Context, id uuid.UUID) (RoomDetails, error) {
	resp, err := doWithRetry(ctx, c.client, http.MethodGet, c.baseURL+"/api/rooms/"+id.String())
	if err != nil {
		return RoomDetails{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return RoomDetails{}, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return RoomDetails{}, fmt.Errorf("hotel service returned %d", resp.StatusCode)
	}
	var room RoomDetails
	return room, json.NewDecoder(resp.Body).Decode(&room)
}

func (c *HTTPGuestClient) GuestExists(ctx context.Context, id uuid.UUID) (bool, error) {
	resp, err := doWithRetry(ctx, c.client, http.MethodGet, c.baseURL+"/api/guests/"+id.String())
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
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
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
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
