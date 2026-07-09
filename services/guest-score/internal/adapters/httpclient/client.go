package httpclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/app"
	"github.com/google/uuid"
)

type Client struct {
	http     *http.Client
	guestURL string
	hotelURL string
}

func New(guestURL, hotelURL string, timeout time.Duration) *Client {
	return &Client{
		http:     &http.Client{Timeout: timeout},
		guestURL: strings.TrimRight(guestURL, "/"),
		hotelURL: strings.TrimRight(hotelURL, "/"),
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
	if err := c.getJSON(ctx, c.guestURL+"/api/guests/"+guestID.String(), &body); errors.Is(err, errNotFound) {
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
	if err := c.getJSON(ctx, endpoint, &body); errors.Is(err, errNotFound) {
		return app.RoomProfile{}, app.ErrRoomNotFound
	} else if err != nil {
		return app.RoomProfile{}, err
	}
	return app.RoomProfile{ID: body.ID, Type: body.Type, PricePerNightCents: body.PricePerNightCents, MaxGuests: body.MaxGuests}, nil
}

func (c *Client) getJSON(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

var errNotFound = errors.New("upstream status 404")
