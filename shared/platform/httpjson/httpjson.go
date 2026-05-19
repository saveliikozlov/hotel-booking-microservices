package httpjson

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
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
		return err
	}
	if dec.More() {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}
