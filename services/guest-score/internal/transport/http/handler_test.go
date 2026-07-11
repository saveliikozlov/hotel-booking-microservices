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
	req    app.EvaluationRequest
}

func (f *fakeService) Evaluate(_ context.Context, req app.EvaluationRequest) (app.Evaluation, error) {
	f.req = req
	return f.result, f.err
}

func TestEvaluateReturnsDecision(t *testing.T) {
	guestID := uuid.New()
	roomID := uuid.New()
	svc := &fakeService{result: app.Evaluation{
		GuestID:  guestID,
		RoomID:   roomID,
		Score:    75,
		Decision: app.DecisionApproved,
		Reasons:  []string{"known_guest"},
	}}
	h := NewHandler(svc)
	body := `{"guestId":"` + guestID.String() + `","roomId":"` + roomID.String() + `","guestCount":2,"nights":3}`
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
	if svc.req.GuestID != guestID || svc.req.RoomID != roomID || svc.req.GuestCount != 2 || svc.req.Nights != 3 {
		t.Fatalf("service request = %+v", svc.req)
	}
}

func TestEvaluateRequiresGuestID(t *testing.T) {
	h := NewHandler(&fakeService{})
	req := httptest.NewRequest(http.MethodPost, "/guest-score/evaluate", strings.NewReader(`{"guestId":"00000000-0000-0000-0000-000000000000"}`))
	rec := httptest.NewRecorder()

	h.Evaluate(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestEvaluateRequiresRoomIDGuestCountAndNights(t *testing.T) {
	h := NewHandler(&fakeService{})
	body := `{"guestId":"` + uuid.NewString() + `","roomId":"00000000-0000-0000-0000-000000000000","guestCount":0,"nights":0}`
	req := httptest.NewRequest(http.MethodPost, "/guest-score/evaluate", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Evaluate(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestEvaluateReturns503WhenSignalUnavailable(t *testing.T) {
	h := NewHandler(&fakeService{
		err: app.ErrSignalUnavailable,
	})
	body := `{"guestId":"` + uuid.NewString() + `","roomId":"` + uuid.NewString() + `","guestCount":1,"nights":1}`
	req := httptest.NewRequest(http.MethodPost, "/guest-score/evaluate", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Evaluate(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestEvaluateReturns503OnUnexpectedError(t *testing.T) {
	h := NewHandler(&fakeService{err: errors.New("boom")})
	body := `{"guestId":"` + uuid.NewString() + `","roomId":"` + uuid.NewString() + `","guestCount":1,"nights":1}`
	req := httptest.NewRequest(http.MethodPost, "/guest-score/evaluate", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.Evaluate(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}
