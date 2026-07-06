package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/google/uuid"
)

type GuestScoreClient struct {
	http    *http.Client
	baseURL string
}

func NewGuestScoreClient(baseURL string, timeout time.Duration) *GuestScoreClient {
	return &GuestScoreClient{
		http:    &http.Client{Timeout: timeout},
		baseURL: strings.TrimRight(baseURL, "/"),
	}
}

type evaluateRequest struct {
	GuestID uuid.UUID `json:"guestId"`
}

type evaluateResponse struct {
	GuestID  uuid.UUID `json:"guestId"`
	Score    int       `json:"score"`
	Decision string    `json:"decision"`
}

func (c *GuestScoreClient) Evaluate(ctx context.Context, guestID uuid.UUID) (app.GuestScoreEvaluation, error) {
	payload, err := json.Marshal(evaluateRequest{GuestID: guestID})
	if err != nil {
		return app.GuestScoreEvaluation{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/guest-score/evaluate", bytes.NewReader(payload))
	if err != nil {
		return app.GuestScoreEvaluation{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return app.GuestScoreEvaluation{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return app.GuestScoreEvaluation{}, fmt.Errorf("guest score status %d", resp.StatusCode)
	}
	var body evaluateResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return app.GuestScoreEvaluation{}, err
	}
	return app.GuestScoreEvaluation{GuestID: body.GuestID, Score: body.Score, Decision: body.Decision}, nil
}
