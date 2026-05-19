package httptransport

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"booking/services/guest/internal/app"
	"booking/shared/platform/httpjson"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Service interface {
	List(ctx context.Context) ([]app.Guest, error)
	Get(ctx context.Context, id uuid.UUID) (app.Guest, error)
	GetByEmail(ctx context.Context, email string) (app.Guest, error)
	Create(ctx context.Context, args app.CreateGuestArgs) (app.Guest, error)
	Update(ctx context.Context, id uuid.UUID, args app.UpdateGuestArgs) (app.Guest, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// list godoc
// @Summary List guests
// @Tags guests
// @Produce json
// @Success 200 {array} app.Guest
// @Router /api/guests [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	guests, err := h.service.List(r.Context())
	if err != nil {
		internalError(w, r, "list guests", err)
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, guests)
}

// get godoc
// @Summary Get guest
// @Tags guests
// @Produce json
// @Param id path string true "Guest ID"
// @Success 200 {object} app.Guest
// @Router /api/guests/{id} [get]
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	g, err := h.service.Get(r.Context(), id)
	writeResult(w, r, g, err)
}

// getByEmail godoc
// @Summary Get guest by email
// @Tags guests
// @Produce json
// @Param email query string true "Email"
// @Success 200 {object} app.Guest
// @Router /api/guests/by-email [get]
func (h *Handler) getByEmail(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.URL.Query().Get("email"))
	if email == "" {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "email is required")
		return
	}
	g, err := h.service.GetByEmail(r.Context(), email)
	writeResult(w, r, g, err)
}

// create godoc
// @Summary Create guest
// @Tags guests
// @Accept json
// @Produce json
// @Param guest body httptransport.CreateGuestRequest true "Guest input"
// @Success 201 {object} app.Guest
// @Router /api/guests [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var request CreateGuestRequest
	if err := httpjson.Decode(r, &request); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "invalid JSON body")
		return
	}
	g, err := h.service.Create(r.Context(), app.CreateGuestArgs{
		FirstName: request.FirstName,
		LastName:  request.LastName,
		Email:     request.Email,
		Phone:     request.Phone,
	})
	writeCreated(w, r, g, err)
}

// update godoc
// @Summary Update guest
// @Tags guests
// @Accept json
// @Produce json
// @Param id path string true "Guest ID"
// @Param guest body httptransport.UpdateGuestRequest true "Guest input"
// @Success 200 {object} app.Guest
// @Router /api/guests/{id} [put]
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var request UpdateGuestRequest
	if err := httpjson.Decode(r, &request); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "validation_error", "invalid JSON body")
		return
	}
	g, err := h.service.Update(r.Context(), id, app.UpdateGuestArgs{
		FirstName: request.FirstName,
		LastName:  request.LastName,
		Email:     request.Email,
		Phone:     request.Phone,
	})
	writeResult(w, r, g, err)
}

// delete godoc
// @Summary Delete guest
// @Tags guests
// @Param id path string true "Guest ID"
// @Success 204
// @Router /api/guests/{id} [delete]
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
