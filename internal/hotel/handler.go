package hotel

import (
	"errors"
	"log/slog"
	"net/http"

	"booking/internal/platform/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	repo *Repository
}

func NewHandler(repo *Repository) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/api/hotels", h.listHotels)
	r.Post("/api/hotels", h.createHotel)
	r.Get("/api/hotels/{id}", h.getHotel)
	r.Put("/api/hotels/{id}", h.updateHotel)
	r.Delete("/api/hotels/{id}", h.deleteHotel)
	r.Get("/api/rooms", h.listRooms)
	r.Post("/api/rooms", h.createRoom)
	r.Get("/api/rooms/{id}", h.getRoom)
	r.Put("/api/rooms/{id}", h.updateRoom)
	r.Delete("/api/rooms/{id}", h.deleteRoom)
}

// listHotels godoc
// @Summary List hotels
// @Tags hotels
// @Produce json
// @Success 200 {array} Hotel
// @Router /api/hotels [get]
func (h *Handler) listHotels(w http.ResponseWriter, r *http.Request) {
	hotels, err := h.repo.ListHotels(r.Context())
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
// @Success 200 {object} Hotel
// @Router /api/hotels/{id} [get]
func (h *Handler) getHotel(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	hotel, err := h.repo.GetHotel(r.Context(), id)
	writeResult(w, r, hotel, err)
}

// createHotel godoc
// @Summary Create hotel
// @Tags hotels
// @Accept json
// @Produce json
// @Param hotel body HotelInput true "Hotel input"
// @Success 201 {object} Hotel
// @Router /api/hotels [post]
func (h *Handler) createHotel(w http.ResponseWriter, r *http.Request) {
	var input HotelInput
	if err := httpjson.Decode(r, &input); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "invalid JSON body")
		return
	}
	if msg := ValidateHotelInput(&input); msg != "" {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", msg)
		return
	}
	hotel, err := h.repo.CreateHotel(r.Context(), input)
	writeCreated(w, r, hotel, err)
}

// updateHotel godoc
// @Summary Update hotel
// @Tags hotels
// @Accept json
// @Produce json
// @Param id path string true "Hotel ID"
// @Param hotel body HotelInput true "Hotel input"
// @Success 200 {object} Hotel
// @Router /api/hotels/{id} [put]
func (h *Handler) updateHotel(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var input HotelInput
	if err := httpjson.Decode(r, &input); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "invalid JSON body")
		return
	}
	if msg := ValidateHotelInput(&input); msg != "" {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", msg)
		return
	}
	hotel, err := h.repo.UpdateHotel(r.Context(), id, input)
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
	writeDelete(w, r, h.repo.DeleteHotel(r.Context(), id))
}

// listRooms godoc
// @Summary List rooms
// @Tags rooms
// @Produce json
// @Param hotelId query string false "Hotel ID"
// @Success 200 {array} Room
// @Router /api/rooms [get]
func (h *Handler) listRooms(w http.ResponseWriter, r *http.Request) {
	var hotelID *uuid.UUID
	if value := r.URL.Query().Get("hotelId"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil {
			httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "hotelId must be a UUID")
			return
		}
		hotelID = &id
	}
	rooms, err := h.repo.ListRooms(r.Context(), hotelID)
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
// @Success 200 {object} Room
// @Router /api/rooms/{id} [get]
func (h *Handler) getRoom(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	room, err := h.repo.GetRoom(r.Context(), id)
	writeResult(w, r, room, err)
}

// createRoom godoc
// @Summary Create room
// @Tags rooms
// @Accept json
// @Produce json
// @Param room body RoomInput true "Room input"
// @Success 201 {object} Room
// @Router /api/rooms [post]
func (h *Handler) createRoom(w http.ResponseWriter, r *http.Request) {
	var input RoomInput
	if err := httpjson.Decode(r, &input); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "invalid JSON body")
		return
	}
	if msg := ValidateRoomInput(&input, true); msg != "" {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", msg)
		return
	}
	room, err := h.repo.CreateRoom(r.Context(), input)
	writeCreated(w, r, room, err)
}

// updateRoom godoc
// @Summary Update room
// @Tags rooms
// @Accept json
// @Produce json
// @Param id path string true "Room ID"
// @Param room body RoomInput true "Room input"
// @Success 200 {object} Room
// @Router /api/rooms/{id} [put]
func (h *Handler) updateRoom(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var input RoomInput
	if err := httpjson.Decode(r, &input); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "invalid JSON body")
		return
	}
	if msg := ValidateRoomInput(&input, false); msg != "" {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", msg)
		return
	}
	room, err := h.repo.UpdateRoom(r.Context(), id, input)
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
	writeDelete(w, r, h.repo.DeleteRoom(r.Context(), id))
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
	switch {
	case errors.Is(err, ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, ErrReferenced), errors.Is(err, ErrDuplicate):
		httpjson.WriteError(w, http.StatusConflict, "conflict", err.Error())
	default:
		internalError(w, r, "request failed", err)
	}
}

func internalError(w http.ResponseWriter, r *http.Request, msg string, err error) {
	slog.Error(msg, "error", err, "method", r.Method, "path", r.URL.Path)
	httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
}
