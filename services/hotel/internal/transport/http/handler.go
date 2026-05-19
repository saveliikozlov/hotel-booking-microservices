package httptransport

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Service interface {
	ListHotels(ctx context.Context, page pagination.Page, includeRooms bool) ([]app.Hotel, error)
	GetHotel(ctx context.Context, id uuid.UUID, includeRooms bool) (app.Hotel, error)
	CreateHotel(ctx context.Context, args app.CreateHotelArgs) (app.Hotel, error)
	UpdateHotel(ctx context.Context, id uuid.UUID, args app.UpdateHotelArgs) (app.Hotel, error)
	DeleteHotel(ctx context.Context, id uuid.UUID) error
	ListRooms(ctx context.Context, hotelID *uuid.UUID, page pagination.Page) ([]app.Room, error)
	GetRoom(ctx context.Context, id uuid.UUID) (app.Room, error)
	CreateRoom(ctx context.Context, args app.CreateRoomArgs) (app.Room, error)
	UpdateRoom(ctx context.Context, id uuid.UUID, args app.UpdateRoomArgs) (app.Room, error)
	DeleteRoom(ctx context.Context, id uuid.UUID) error
}

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// parseIncludeRooms returns true when ?include= contains "rooms".
func parseIncludeRooms(r *http.Request) bool {
	for _, v := range strings.Split(r.URL.Query().Get("include"), ",") {
		if strings.TrimSpace(v) == "rooms" {
			return true
		}
	}
	return false
}

// listHotels godoc
// @Summary List hotels
// @Tags hotels
// @Produce json
// @Param include query string false "Comma-separated resources to include, e.g. rooms"
// @Param limit query int false "Page limit (default 100, max 500)"
// @Param offset query int false "Page offset (default 0)"
// @Success 200 {array} app.Hotel
// @Router /api/hotels [get]
func (h *Handler) listHotels(w http.ResponseWriter, r *http.Request) {
	page, err := pagination.Parse(r)
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	hotels, err := h.service.ListHotels(r.Context(), page, parseIncludeRooms(r))
	if err != nil {
		internalError(w, r, "list hotels", err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, hotels)
}

// getHotel godoc
// @Summary Get hotel
// @Tags hotels
// @Produce json
// @Param id path string true "Hotel ID"
// @Param include query string false "Comma-separated resources to include, e.g. rooms"
// @Success 200 {object} app.Hotel
// @Router /api/hotels/{id} [get]
func (h *Handler) getHotel(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	hotel, err := h.service.GetHotel(r.Context(), id, parseIncludeRooms(r))
	writeResult(w, r, hotel, err)
}

// createHotel godoc
// @Summary Create hotel
// @Tags hotels
// @Accept json
// @Produce json
// @Param hotel body httptransport.CreateHotelRequest true "Hotel input"
// @Success 201 {object} app.Hotel
// @Router /api/hotels [post]
func (h *Handler) createHotel(w http.ResponseWriter, r *http.Request) {
	var request CreateHotelRequest
	if err := httpjson.Decode(r, &request); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "invalid JSON body")
		return
	}
	hotel, err := h.service.CreateHotel(r.Context(), app.CreateHotelArgs{
		Name:        request.Name,
		Address:     request.Address,
		City:        request.City,
		StarRating:  request.StarRating,
		Description: request.Description,
	})
	writeCreated(w, r, hotel, err)
}

// updateHotel godoc
// @Summary Update hotel
// @Tags hotels
// @Accept json
// @Produce json
// @Param id path string true "Hotel ID"
// @Param hotel body httptransport.UpdateHotelRequest true "Hotel input"
// @Success 200 {object} app.Hotel
// @Router /api/hotels/{id} [put]
func (h *Handler) updateHotel(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var request UpdateHotelRequest
	if err := httpjson.Decode(r, &request); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "invalid JSON body")
		return
	}
	hotel, err := h.service.UpdateHotel(r.Context(), id, app.UpdateHotelArgs{
		Name:        request.Name,
		Address:     request.Address,
		City:        request.City,
		StarRating:  request.StarRating,
		Description: request.Description,
	})
	writeResult(w, r, hotel, err)
}

// deleteHotel godoc
// @Summary Delete hotel
// @Tags hotels
// @Param id path string true "Hotel ID"
// @Success 204
// @Router /api/hotels/{id} [delete]
func (h *Handler) deleteHotel(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	writeDelete(w, r, h.service.DeleteHotel(r.Context(), id))
}

// listRooms godoc
// @Summary List rooms
// @Tags rooms
// @Produce json
// @Param hotelId query string false "Hotel ID"
// @Param limit query int false "Page limit (default 100, max 500)"
// @Param offset query int false "Page offset (default 0)"
// @Success 200 {array} app.Room
// @Router /api/rooms [get]
func (h *Handler) listRooms(w http.ResponseWriter, r *http.Request) {
	page, err := pagination.Parse(r)
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	var hotelID *uuid.UUID
	if value := r.URL.Query().Get("hotelId"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil {
			httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "hotelId must be a UUID")
			return
		}
		hotelID = &id
	}
	rooms, err := h.service.ListRooms(r.Context(), hotelID, page)
	if err != nil {
		internalError(w, r, "list rooms", err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, rooms)
}

// getRoom godoc
// @Summary Get room
// @Tags rooms
// @Produce json
// @Param id path string true "Room ID"
// @Success 200 {object} app.Room
// @Router /api/rooms/{id} [get]
func (h *Handler) getRoom(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	room, err := h.service.GetRoom(r.Context(), id)
	writeResult(w, r, room, err)
}

// createRoom godoc
// @Summary Create room
// @Tags rooms
// @Accept json
// @Produce json
// @Param room body httptransport.CreateRoomRequest true "Room input"
// @Success 201 {object} app.Room
// @Router /api/rooms [post]
func (h *Handler) createRoom(w http.ResponseWriter, r *http.Request) {
	var request CreateRoomRequest
	if err := httpjson.Decode(r, &request); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "invalid JSON body")
		return
	}
	room, err := h.service.CreateRoom(r.Context(), app.CreateRoomArgs{
		HotelID:            request.HotelID,
		RoomNumber:         request.RoomNumber,
		Type:               request.Type,
		PricePerNightCents: request.PricePerNightCents,
		MaxGuests:          request.MaxGuests,
	})
	writeCreated(w, r, room, err)
}

// updateRoom godoc
// @Summary Update room
// @Tags rooms
// @Accept json
// @Produce json
// @Param id path string true "Room ID"
// @Param room body httptransport.UpdateRoomRequest true "Room input"
// @Success 200 {object} app.Room
// @Router /api/rooms/{id} [put]
func (h *Handler) updateRoom(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var request UpdateRoomRequest
	if err := httpjson.Decode(r, &request); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "invalid JSON body")
		return
	}
	room, err := h.service.UpdateRoom(r.Context(), id, app.UpdateRoomArgs{
		RoomNumber:         request.RoomNumber,
		Type:               request.Type,
		PricePerNightCents: request.PricePerNightCents,
		MaxGuests:          request.MaxGuests,
	})
	writeResult(w, r, room, err)
}

// deleteRoom godoc
// @Summary Delete room
// @Tags rooms
// @Param id path string true "Room ID"
// @Success 204
// @Router /api/rooms/{id} [delete]
func (h *Handler) deleteRoom(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	writeDelete(w, r, h.service.DeleteRoom(r.Context(), id))
}

func parseUUIDParam(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", name+" must be a UUID")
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
	var validationErr app.ValidationError
	switch {
	case errors.As(err, &validationErr):
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", validationErr.Message)
	case errors.Is(err, app.ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, app.ErrReferenced), errors.Is(err, app.ErrDuplicate):
		httpjson.WriteError(w, http.StatusConflict, "conflict", err.Error())
	default:
		internalError(w, r, "request failed", err)
	}
}

func internalError(w http.ResponseWriter, r *http.Request, msg string, err error) {
	slog.Error(msg, "error", err, "method", r.Method, "path", r.URL.Path)
	httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
}
