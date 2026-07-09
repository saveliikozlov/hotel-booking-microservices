package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestGuestScoreClientSendsBookingRiskInputs(t *testing.T) {
	guestID := uuid.New()
	roomID := uuid.New()
	var got map[string]any
	client := NewGuestScoreClient("http://guest-score-service", time.Second)
	client.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/guest-score/evaluate" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewBufferString(`{"guestId":"` + guestID.String() + `","roomId":"` + roomID.String() + `","score":60,"decision":"approved"}`)),
		}, nil
	})

	evaluation, err := client.Evaluate(context.Background(), guestID, roomID, 2, 3)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if evaluation.Decision != "approved" {
		t.Fatalf("decision = %s", evaluation.Decision)
	}
	if got["guestId"] != guestID.String() || got["roomId"] != roomID.String() || got["guestCount"] != float64(2) || got["nights"] != float64(3) {
		t.Fatalf("request body = %#v", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
