package booking

import (
	"context"
	"encoding/json"
	"fmt"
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/rooms/"+id.String(), nil)
	if err != nil {
		return RoomDetails{}, err
	}
	resp, err := c.client.Do(req)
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/guests/"+id.String(), nil)
	if err != nil {
		return false, err
	}
	resp, err := c.client.Do(req)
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
