package httpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/app"
	"github.com/google/uuid"
)

type Client struct {
	http         *http.Client
	guestURL     string
	analyticsURL string
	analyticsKey string
}

func New(guestURL, analyticsURL, analyticsKey string, timeout time.Duration) *Client {
	return &Client{
		http:         &http.Client{Timeout: timeout},
		guestURL:     strings.TrimRight(guestURL, "/"),
		analyticsURL: strings.TrimRight(analyticsURL, "/"),
		analyticsKey: analyticsKey,
	}
}

type guestResponse struct {
	ID    uuid.UUID `json:"id"`
	Email string    `json:"email"`
	Phone string    `json:"phone"`
}

func (c *Client) GetGuest(ctx context.Context, guestID uuid.UUID) (app.GuestProfile, error) {
	var body guestResponse
	if err := c.getJSON(ctx, c.guestURL+"/api/guests/"+guestID.String(), "", &body); err != nil {
		return app.GuestProfile{}, err
	}
	return app.GuestProfile{ID: body.ID, Email: body.Email, Phone: body.Phone}, nil
}

type bookingSummaryResponse struct {
	GuestID           uuid.UUID `json:"guestId"`
	CompletedBookings int64     `json:"completedBookings"`
	CancelledBookings int64     `json:"cancelledBookings"`
	RecentBookings    int64     `json:"recentBookings"`
}

func (c *Client) GuestBookingSummary(ctx context.Context, guestID uuid.UUID) (app.GuestBookingSummary, error) {
	endpoint := c.analyticsURL + "/analytics/guest-booking-summary?guestId=" + url.QueryEscape(guestID.String())
	var body bookingSummaryResponse
	if err := c.getJSON(ctx, endpoint, c.analyticsKey, &body); err != nil {
		return app.GuestBookingSummary{}, err
	}
	return app.GuestBookingSummary{
		GuestID:           body.GuestID,
		CompletedBookings: body.CompletedBookings,
		CancelledBookings: body.CancelledBookings,
		RecentBookings:    body.RecentBookings,
	}, nil
}

func (c *Client) getJSON(ctx context.Context, endpoint, internalToken string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	if internalToken != "" {
		req.Header.Set("X-Internal-Token", internalToken)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
