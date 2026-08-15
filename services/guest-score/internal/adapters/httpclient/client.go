package httpclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/resilience"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

type Client struct {
	http          *http.Client
	guestURL      string
	hotelURL      string
	guestPipeline *resilience.Pipeline
	hotelPipeline *resilience.Pipeline
}

func New(guestURL, hotelURL string, timeout time.Duration) *Client {
	settings := resilience.DefaultSettings()
	if timeout > 0 {
		settings.TotalRequestTimeout = timeout
		if settings.PerAttemptTimeout > timeout {
			settings.PerAttemptTimeout = timeout
		}
	}
	return NewWithSettings(guestURL, hotelURL, settings)
}

func NewWithSettings(guestURL, hotelURL string, settings resilience.Settings) *Client {
	return &Client{
		http:          &http.Client{Transport: otelhttp.NewTransport(http.DefaultTransport)},
		guestURL:      strings.TrimRight(guestURL, "/"),
		hotelURL:      strings.TrimRight(hotelURL, "/"),
		guestPipeline: resilience.New("guest-service", settings),
		hotelPipeline: resilience.New("hotel-service", settings),
	}
}

type guestResponse struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	CreatedAt time.Time `json:"createdAt"`
}

func (c *Client) GetGuest(ctx context.Context, guestID uuid.UUID) (app.GuestProfile, error) {
	var body guestResponse
	if err := c.getJSON(ctx, c.guestPipeline, c.guestURL+"/api/guests/"+guestID.String(), &body); errors.Is(err, errNotFound) {
		return app.GuestProfile{}, app.ErrGuestNotFound
	} else if err != nil {
		return app.GuestProfile{}, err
	}
	return app.GuestProfile{ID: body.ID, Email: body.Email, Phone: body.Phone, CreatedAt: body.CreatedAt}, nil
}

type roomResponse struct {
	ID                 uuid.UUID `json:"id"`
	Type               string    `json:"type"`
	PricePerNightCents int       `json:"pricePerNightCents"`
	MaxGuests          int       `json:"maxGuests"`
}

func (c *Client) GetRoom(ctx context.Context, roomID uuid.UUID) (app.RoomProfile, error) {
	endpoint := c.hotelURL + "/api/rooms/" + url.PathEscape(roomID.String())
	var body roomResponse
	if err := c.getJSON(ctx, c.hotelPipeline, endpoint, &body); errors.Is(err, errNotFound) {
		return app.RoomProfile{}, app.ErrRoomNotFound
	} else if err != nil {
		return app.RoomProfile{}, err
	}
	return app.RoomProfile{ID: body.ID, Type: body.Type, PricePerNightCents: body.PricePerNightCents, MaxGuests: body.MaxGuests}, nil
}

func (c *Client) getJSON(ctx context.Context, pipeline *resilience.Pipeline, endpoint string, out any) error {
	body, err := pipeline.Execute(ctx, func(attemptCtx context.Context) ([]byte, error) {
		req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", resilience.ErrTransient, err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode == http.StatusNotFound {
			return nil, errNotFound
		}
		if resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError {
			return nil, fmt.Errorf("%w: upstream status %d", resilience.ErrTransient, resp.StatusCode)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("upstream status %d", resp.StatusCode)
		}
		result, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("%w: read upstream response: %v", resilience.ErrTransient, err)
		}
		return result, nil
	})
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

var errNotFound = errors.New("upstream status 404")
