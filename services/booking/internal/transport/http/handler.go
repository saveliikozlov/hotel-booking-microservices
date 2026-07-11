package httptransport

import (
	"context"
	"errors"
	"net/http"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Service interface {
	List(ctx context.Context, page pagination.Page) ([]app.Booking, error)
	GetView(ctx context.Context, id uuid.UUID) (app.Booking, *app.SagaView, error)
	Create(ctx context.Context, args app.CreateBookingArgs) (app.Booking, error)
	Availability(ctx context.Context, args app.CheckAvailabilityArgs) (app.Availability, error)
	Cancel(ctx context.Context, id uuid.UUID) (app.Booking, error)
	Complete(ctx context.Context, id uuid.UUID) (app.Booking, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// list godoc
// @Summary List bookings
// @Tags bookings
// @Produce json
// @Param limit query int false "Page limit (default 100, max 500)"
// @Param offset query int false "Page offset (default 0)"
// @Success 200 {array} app.Booking
// @Router /api/bookings [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, err := pagination.Parse(r)
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	bookings, err := h.service.List(r.Context(), page)
	if err != nil {
		internalError(w, r, "list bookings", err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, bookings)
}

// get godoc
// @Summary Get booking
// @Tags bookings
// @Produce json
// @Param id path string true "Booking ID"
// @Success 200 {object} BookingView
// @Router /api/bookings/{id} [get]
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	booking, saga, err := h.service.GetView(r.Context(), id)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, BookingView{Booking: booking, Saga: saga})
}

// create godoc
// @Summary Create pending booking (starts saga)
// @Tags bookings
// @Accept json
// @Produce json
// @Param booking body httptransport.CreateBookingRequest true "Booking input"
// @Success 202 {object} CreateBookingResponse
// @Router /api/bookings [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var request CreateBookingRequest
	if err := httpjson.Decode(r, &request); err != nil {
		httpjson.WriteDecodeError(w, err)
		return
	}
	created, err := h.service.Create(r.Context(), app.CreateBookingArgs{
		GuestIDs:                 request.GuestIDs,
		RoomID:                   request.RoomID,
		CheckInDate:              request.CheckInDate,
		CheckOutDate:             request.CheckOutDate,
		ForceConfirmationFailure: request.ForceConfirmationFailure,
	})
	if err != nil {
		writeErr(w, r, err)
		return
	}
	correlationID := correlation.IDFromContext(r.Context())
	w.Header().Set("Location", "/api/bookings/"+created.ID.String())
	w.Header().Set("X-Correlation-Id", correlationID)
	httpjson.WriteJSON(w, http.StatusAccepted, CreateBookingResponse{Booking: created, CorrelationID: correlationID})
}

// availability godoc
// @Summary Check booking-derived room availability
// @Tags bookings
// @Produce json
// @Param roomId query string true "Room ID"
// @Param checkIn query string true "Check-in date YYYY-MM-DD"
// @Param checkOut query string true "Check-out date YYYY-MM-DD"
// @Success 200 {object} app.Availability
// @Router /api/bookings/availability [get]
func (h *Handler) availability(w http.ResponseWriter, r *http.Request) {
	roomID, err := uuid.Parse(r.URL.Query().Get("roomId"))
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "roomId must be a UUID")
		return
	}
	result, err := h.service.Availability(r.Context(), app.CheckAvailabilityArgs{
		RoomID:       roomID,
		CheckInDate:  r.URL.Query().Get("checkIn"),
		CheckOutDate: r.URL.Query().Get("checkOut"),
	})
	writeResult(w, r, result, err)
}

// cancel godoc
// @Summary Cancel booking
// @Tags bookings
// @Produce json
// @Param id path string true "Booking ID"
// @Success 200 {object} app.Booking
// @Router /api/bookings/{id}/cancel [patch]
func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	result, err := h.service.Cancel(r.Context(), id)
	writeResult(w, r, result, err)
}

// complete godoc
// @Summary Complete booking
// @Tags bookings
// @Produce json
// @Param id path string true "Booking ID"
// @Success 200 {object} app.Booking
// @Router /api/bookings/{id}/complete [patch]
func (h *Handler) complete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	result, err := h.service.Complete(r.Context(), id)
	writeResult(w, r, result, err)
}

// delete godoc
// @Summary Delete booking
// @Tags bookings
// @Param id path string true "Booking ID"
// @Success 204
// @Router /api/bookings/{id} [delete]
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	writeDelete(w, r, h.service.Delete(r.Context(), id))
}

func parseID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "id must be a UUID")
		return uuid.Nil, false
	}
	return id, true
}

func writeResult(w http.ResponseWriter, r *http.Request, value any, err error) {
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, value)
}

func writeDelete(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		writeErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	var validationErr app.ValidationError
	switch {
	case errors.As(err, &validationErr):
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", validationErr.Message)
	case errors.Is(err, app.ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, app.ErrUnauthenticated):
		httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
	case errors.Is(err, app.ErrForbidden):
		httpjson.WriteError(w, http.StatusForbidden, "forbidden", "booking belongs to another user")
	case errors.Is(err, app.ErrGuestCapacityExceeded):
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "guest count exceeds room capacity")
	case errors.Is(err, app.ErrGuestMissing):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "guest not found")
	case errors.Is(err, app.ErrPrepaymentRequired):
		httpjson.WriteError(w, http.StatusPaymentRequired, "prepayment_required", "guest score requires prepayment")
	case errors.Is(err, app.ErrGuestScoreDeclined):
		httpjson.WriteError(w, http.StatusForbidden, "guest_score_declined", "guest score declined this booking")
	case errors.Is(err, app.ErrGuestScoreUnavailable):
		httpjson.WriteError(w, http.StatusServiceUnavailable, "guest_score_unavailable", "guest score service is unavailable")
	case errors.Is(err, app.ErrRoomReplicaUnavailable):
		httpjson.WriteError(w, http.StatusServiceUnavailable, "replica_unavailable", "room replica unavailable")
	case errors.Is(err, app.ErrConflict):
		httpjson.WriteError(w, http.StatusConflict, "booking_conflict", "room is not available for the requested date range")
	case errors.Is(err, app.ErrReferenced):
		httpjson.WriteError(w, http.StatusConflict, "conflict", "cannot delete: booking is referenced by another resource")
	case errors.Is(err, app.ErrInvalidTransition):
		httpjson.WriteError(w, http.StatusConflict, "conflict", "invalid booking status transition")
	default:
		internalError(w, r, "request failed", err)
	}
}

func internalError(w http.ResponseWriter, r *http.Request, msg string, err error) {
	LoggerFromContext(r.Context()).ErrorContext(r.Context(), msg, "error", err, "method", r.Method, "path", r.URL.Path)
	httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
}
