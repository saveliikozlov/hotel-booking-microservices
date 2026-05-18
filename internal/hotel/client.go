package hotel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

type BookingAvailabilityClient interface {
	CheckAvailability(ctx context.Context, roomID uuid.UUID, checkIn string, checkOut string) (Availability, error)
}

type HTTPBookingClient struct {
	baseURL string
	client  *http.Client
}

type DownstreamStatusError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e DownstreamStatusError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("booking service returned %d", e.StatusCode)
}

func NewHTTPBookingClient(baseURL string) *HTTPBookingClient {
	return &HTTPBookingClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: 5 * time.Second},
	}
}

func (c *HTTPBookingClient) CheckAvailability(ctx context.Context, roomID uuid.UUID, checkIn string, checkOut string) (Availability, error) {
	u, err := url.Parse(c.baseURL + "/api/bookings/availability")
	if err != nil {
		return Availability{}, err
	}
	q := u.Query()
	q.Set("roomId", roomID.String())
	q.Set("checkIn", checkIn)
	q.Set("checkOut", checkOut)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Availability{}, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return Availability{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var body struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		return Availability{}, DownstreamStatusError{
			StatusCode: resp.StatusCode,
			Code:       body.Error.Code,
			Message:    body.Error.Message,
		}
	}
	var result Availability
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return Availability{}, err
	}
	return result, nil
}
