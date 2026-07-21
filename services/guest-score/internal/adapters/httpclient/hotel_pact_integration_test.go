//go:build integration

package httpclient_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/adapters/httpclient"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/resilience"
	"github.com/google/uuid"
	"github.com/pact-foundation/pact-go/v2/consumer"
	"github.com/pact-foundation/pact-go/v2/matchers"
)

const (
	contractRoomID        = "8d729b14-7dd3-4d64-8c72-24bc35fb25d3"
	missingContractRoomID = "ea37f34a-66c8-43b1-b852-d83251e2b491"
)

func TestHotelServiceConsumerContract(t *testing.T) {
	pactDir, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "pacts"))
	if err != nil {
		t.Fatalf("resolve pact directory: %v", err)
	}
	roomID := uuid.MustParse(contractRoomID)
	mockProvider, err := consumer.NewV3Pact(consumer.MockHTTPProviderConfig{
		Consumer: "GuestScoreService",
		Provider: "HotelService",
		PactDir:  pactDir,
	})
	if err != nil {
		t.Fatalf("create pact: %v", err)
	}
	mockProvider.
		AddInteraction().
		Given("the contract room exists").
		UponReceiving("a request for a known room").
		WithRequest(http.MethodGet, "/api/rooms/"+contractRoomID).
		WillRespondWith(http.StatusOK, func(response *consumer.V3ResponseBuilder) {
			response.Header("Content-Type", matchers.S("application/json")).JSONBody(matchers.Map{
				"id":                 matchers.S(contractRoomID),
				"type":               matchers.S("Double"),
				"pricePerNightCents": matchers.Integer(12500),
				"maxGuests":          matchers.Integer(2),
			})
		})
	mockProvider.
		AddInteraction().
		Given("the contract room does not exist").
		UponReceiving("a request for a missing room").
		WithRequest(http.MethodGet, "/api/rooms/"+missingContractRoomID).
		WillRespondWith(http.StatusNotFound)

	err = mockProvider.ExecuteTest(t, func(server consumer.MockServerConfig) error {
		client := hotelContractClient(fmt.Sprintf("http://%s:%d", server.Host, server.Port))
		room, err := client.GetRoom(context.Background(), roomID)
		if err != nil {
			return err
		}
		if room.ID != roomID || room.Type != "Double" || room.PricePerNightCents != 12500 || room.MaxGuests != 2 {
			return fmt.Errorf("unexpected room response: %+v", room)
		}
		_, err = client.GetRoom(context.Background(), uuid.MustParse(missingContractRoomID))
		if !errors.Is(err, app.ErrRoomNotFound) {
			return fmt.Errorf("error = %v, want ErrRoomNotFound", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("verify HotelService consumer contract: %v", err)
	}
}

func hotelContractClient(hotelURL string) *httpclient.Client {
	settings := resilience.DefaultSettings()
	settings.MaxRetries = 0
	return httpclient.NewWithSettings("http://guest-service", hotelURL, settings)
}
