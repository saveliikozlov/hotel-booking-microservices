package httpjson

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

type ErrorEnvelope struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Warn("encode response body", "error", err)
	}
}

func WriteError(w http.ResponseWriter, status int, code string, message string) {
	WriteJSON(w, status, ErrorEnvelope{Error: ErrorBody{Code: code, Message: message}})
}

// WriteDecodeError writes a 400 validation_error using the message from a Decode error.
func WriteDecodeError(w http.ResponseWriter, err error) {
	WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
}

// NotFoundHandler returns a JSON 404 envelope. Register with chi.Router.NotFound.
func NotFoundHandler(w http.ResponseWriter, _ *http.Request) {
	WriteError(w, http.StatusNotFound, "not_found", "resource not found")
}

// MethodNotAllowedHandler returns a JSON 405 envelope. Register with chi.Router.MethodNotAllowed.
func MethodNotAllowedHandler(w http.ResponseWriter, _ *http.Request) {
	WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
}

func Decode(r *http.Request, dst any) error {
	defer func() {
		if err := r.Body.Close(); err != nil {
			slog.Warn("close request body", "error", err)
		}
	}()
	dec := json.NewDecoder(r.Body)
	// DisallowUnknownFields is intentional for these internal APIs: clients
	// must not send undocumented fields (helps catch schema drift early).
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return friendlyDecodeError(err)
	}
	if dec.More() {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

// friendlyDecodeError maps raw encoding/json errors to safe, client-readable messages
// so no Go internals are leaked in API responses.
func friendlyDecodeError(err error) error {
	if errors.Is(err, io.EOF) {
		return errors.New("request body must not be empty")
	}
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return fmt.Errorf("field %q has an invalid value", typeErr.Field)
	}
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return errors.New("malformed JSON body")
	}
	// Unknown field: Go emits "json: unknown field \"fieldName\""
	const unknownPrefix = "json: unknown field "
	if msg := err.Error(); strings.HasPrefix(msg, unknownPrefix) {
		field := strings.TrimPrefix(msg, unknownPrefix)
		return fmt.Errorf("unknown field %s", field)
	}
	return errors.New("malformed JSON body")
}
