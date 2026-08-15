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
	contractGuestID        = "9c305db2-eed0-4d96-8f3d-d2f2d505c67e"
	missingContractGuestID = "cf21525f-1ca2-4d70-95dc-ef09835ea269"
	contractGuestCreatedAt = "2026-07-19T12:00:00Z"
)

func TestGuestServiceConsumerContract(t *testing.T) {
	pactDir, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "pacts"))
	if err != nil {
		t.Fatalf("resolve pact directory: %v", err)
	}
	guestID := uuid.MustParse(contractGuestID)
	mockProvider, err := consumer.NewV3Pact(consumer.MockHTTPProviderConfig{
		Consumer: "GuestScoreService",
		Provider: "GuestService",
		PactDir:  pactDir,
	})
	if err != nil {
		t.Fatalf("create pact: %v", err)
	}
	mockProvider.
		AddInteraction().
		Given("the contract guest exists").
		UponReceiving("a request for a known guest").
		WithRequest(http.MethodGet, "/api/guests/"+contractGuestID).
		WillRespondWith(http.StatusOK, func(response *consumer.V3ResponseBuilder) {
			response.Header("Content-Type", matchers.S("application/json")).JSONBody(matchers.Map{
				"id":        matchers.S(contractGuestID),
				"email":     matchers.S("contract.guest@example.com"),
				"phone":     matchers.S("+380501234567"),
				"createdAt": matchers.Regex(contractGuestCreatedAt, `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$`),
			})
		})
	mockProvider.
		AddInteraction().
		Given("the contract guest does not exist").
		UponReceiving("a request for a missing guest").
		WithRequest(http.MethodGet, "/api/guests/"+missingContractGuestID).
		WillRespondWith(http.StatusNotFound)

	err = mockProvider.ExecuteTest(t, func(server consumer.MockServerConfig) error {
		client := contractClient(fmt.Sprintf("http://%s:%d", server.Host, server.Port))
		guest, err := client.GetGuest(context.Background(), guestID)
		if err != nil {
			return err
		}
		if guest.ID != guestID || guest.Email != "contract.guest@example.com" || guest.Phone != "+380501234567" {
			return fmt.Errorf("unexpected guest response: %+v", guest)
		}
		_, err = client.GetGuest(context.Background(), uuid.MustParse(missingContractGuestID))
		if !errors.Is(err, app.ErrGuestNotFound) {
			return fmt.Errorf("error = %v, want ErrGuestNotFound", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("verify GuestService consumer contract: %v", err)
	}
}

func contractClient(guestURL string) *httpclient.Client {
	settings := resilience.DefaultSettings()
	settings.MaxRetries = 0
	return httpclient.NewWithSettings(guestURL, "http://hotel-service", settings)
}
