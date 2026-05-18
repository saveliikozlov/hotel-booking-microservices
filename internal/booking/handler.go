package booking

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"booking/internal/platform/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	repo    *Repository
	service *Service
}

func NewHandler(repo *Repository, hotelClient HotelClient, guestClient GuestClient) *Handler {
	return &Handler{
		repo:    repo,
		service: NewService(repo, hotelClient, guestClient),
	}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/api/bookings", h.list)
	r.Post("/api/bookings", h.create)
	r.Get("/api/bookings/availability", h.availability)
	r.Get("/api/bookings/{id}", h.get)
	r.Patch("/api/bookings/{id}/confirm", h.confirm)
	r.Patch("/api/bookings/{id}/cancel", h.cancel)
	r.Patch("/api/bookings/{id}/complete", h.complete)
	r.Delete("/api/bookings/{id}", h.delete)
}

// list godoc
// @Summary List bookings
// @Tags bookings
// @Produce json
// @Success 200 {array} Booking
// @Router /api/bookings [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	bookings, err := h.repo.List(r.Context())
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
// @Success 200 {object} Booking
// @Router /api/bookings/{id} [get]
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	booking, err := h.repo.Get(r.Context(), id)
	writeResult(w, r, booking, err)
}

// create godoc
// @Summary Create pending booking
// @Tags bookings
// @Accept json
// @Produce json
// @Param booking body CreateInput true "Booking input"
// @Success 201 {object} Booking
// @Router /api/bookings [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input CreateInput
	if err := httpjson.Decode(r, &input); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "invalid JSON body")
		return
	}
	created, err := h.service.Create(r.Context(), input, time.Now().UTC())
	writeCreated(w, r, created, err)
}

// availability godoc
// @Summary Check booking-derived room availability
// @Tags bookings
// @Produce json
// @Param roomId query string true "Room ID"
// @Param checkIn query string true "Check-in date YYYY-MM-DD"
// @Param checkOut query string true "Check-out date YYYY-MM-DD"
// @Success 200 {object} Availability
// @Router /api/bookings/availability [get]
func (h *Handler) availability(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	roomID, err := uuid.Parse(r.URL.Query().Get("roomId"))
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "roomId must be a UUID")
		return
	}
	checkInText := r.URL.Query().Get("checkIn")
	checkOutText := r.URL.Query().Get("checkOut")
	checkIn, checkOut, msg := ValidateDateRange(checkInText, checkOutText, now)
	if msg != "" {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", msg)
		return
	}
	overlap, err := h.repo.HasActiveOverlap(r.Context(), roomID, checkIn, checkOut, now)
	if err != nil {
		internalError(w, r, "check availability", err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, Availability{
		RoomID:       roomID,
		CheckInDate:  checkInText,
		CheckOutDate: checkOutText,
		Available:    !overlap,
	})
}

// confirm godoc
// @Summary Confirm booking
// @Tags bookings
// @Produce json
// @Param id path string true "Booking ID"
// @Success 200 {object} Booking
// @Router /api/bookings/{id}/confirm [patch]
func (h *Handler) confirm(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	result, err := h.repo.Confirm(r.Context(), id, time.Now().UTC())
	writeResult(w, r, result, err)
}

// cancel godoc
// @Summary Cancel booking
// @Tags bookings
// @Produce json
// @Param id path string true "Booking ID"
// @Success 200 {object} Booking
// @Router /api/bookings/{id}/cancel [patch]
func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	result, err := h.repo.Cancel(r.Context(), id)
	writeResult(w, r, result, err)
}

// complete godoc
// @Summary Complete booking
// @Tags bookings
// @Produce json
// @Param id path string true "Booking ID"
// @Success 200 {object} Booking
// @Router /api/bookings/{id}/complete [patch]
func (h *Handler) complete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	result, err := h.repo.Complete(r.Context(), id)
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
	writeDelete(w, r, h.repo.Delete(r.Context(), id))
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

func writeCreated(w http.ResponseWriter, r *http.Request, value any, err error) {
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httpjson.WriteJSON(w, http.StatusCreated, value)
}

func writeDelete(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		writeErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	var validationErr ValidationError
	switch {
	case errors.As(err, &validationErr):
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", validationErr.Message)
	case errors.Is(err, ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, ErrGuestCapacityExceeded):
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, ErrGuestMissing):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "guest not found")
	case errors.Is(err, ErrHotelService):
		httpjson.WriteError(w, http.StatusBadGateway, "downstream_error", "hotel service unavailable")
	case errors.Is(err, ErrGuestService):
		httpjson.WriteError(w, http.StatusBadGateway, "downstream_error", "guest service unavailable")
	case errors.Is(err, ErrConflict):
		httpjson.WriteError(w, http.StatusConflict, "booking_conflict", "room is not available for the requested date range")
	case errors.Is(err, ErrReferenced), errors.Is(err, ErrExpiredPending), errors.Is(err, ErrInvalidTransition):
		httpjson.WriteError(w, http.StatusConflict, "conflict", err.Error())
	default:
		internalError(w, r, "request failed", err)
	}
}

func internalError(w http.ResponseWriter, r *http.Request, msg string, err error) {
	slog.Error(msg, "error", err, "method", r.Method, "path", r.URL.Path)
	httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
}
