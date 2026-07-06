package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/app"
	"github.com/google/uuid"
)

type fakeService struct {
	result app.Evaluation
	err    error
}

func (f fakeService) Evaluate(context.Context, uuid.UUID) (app.Evaluation, error) {
	return f.result, f.err
}

func TestEvaluateReturnsDecision(t *testing.T) {
	guestID := uuid.New()
	h := NewHandler(fakeService{result: app.Evaluation{
		GuestID:  guestID,
		Score:    75,
		Decision: app.DecisionApproved,
		Reasons:  []string{"known_guest"},
	}})
	body := `{"guestId":"` + guestID.String() + `"}`
	req := httptest.NewRequest(http.MethodPost, "/guest-score/evaluate", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Evaluate(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var response app.Evaluation
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.GuestID != guestID || response.Decision != app.DecisionApproved || response.Score != 75 {
		t.Fatalf("response = %+v", response)
	}
}

func TestEvaluateRequiresGuestID(t *testing.T) {
	h := NewHandler(fakeService{})
	req := httptest.NewRequest(http.MethodPost, "/guest-score/evaluate", strings.NewReader(`{"guestId":"00000000-0000-0000-0000-000000000000"}`))
	rec := httptest.NewRecorder()

	h.Evaluate(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestEvaluateReturnsFailClosedDecision(t *testing.T) {
	guestID := uuid.New()
	h := NewHandler(fakeService{
		result: app.Evaluation{GuestID: guestID, Score: 40, Decision: app.DecisionPrepaymentRequired, Reasons: []string{"signal_unavailable"}},
		err:    app.ErrSignalUnavailable,
	})
	body := `{"guestId":"` + guestID.String() + `"}`
	req := httptest.NewRequest(http.MethodPost, "/guest-score/evaluate", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Evaluate(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestEvaluateReturns503OnUnexpectedError(t *testing.T) {
	h := NewHandler(fakeService{err: errors.New("boom")})
	body := `{"guestId":"` + uuid.NewString() + `"}`
	req := httptest.NewRequest(http.MethodPost, "/guest-score/evaluate", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Evaluate(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}
