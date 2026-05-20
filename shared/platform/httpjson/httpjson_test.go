package httpjson

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testBody struct {
	Name string `json:"name"`
}

func TestDecodeUnknownField(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ok","typo":"oops"}`))
	var dst testBody
	err := Decode(req, &dst)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != `unknown field "typo"` {
		t.Fatalf("message = %q, want %q", err.Error(), `unknown field "typo"`)
	}
}

func TestDecodeEmptyBody(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))
	var dst testBody
	err := Decode(req, &dst)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != "request body must not be empty" {
		t.Fatalf("message = %q, want %q", err.Error(), "request body must not be empty")
	}
}

func TestDecodeMalformedJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{bad json}"))
	var dst testBody
	err := Decode(req, &dst)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != "malformed JSON body" {
		t.Fatalf("message = %q, want %q", err.Error(), "malformed JSON body")
	}
}

func TestDecodeTypeError(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":123}`))
	var dst testBody
	err := Decode(req, &dst)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "invalid value") {
		t.Fatalf("message = %q, want it to contain 'invalid value'", err.Error())
	}
}

func TestNotFoundHandlerReturnsJSONEnvelope(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/no-such-route", nil)
	rec := httptest.NewRecorder()
	NotFoundHandler(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q, want application/json", ct)
	}
	if !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestMethodNotAllowedHandlerReturnsJSONEnvelope(t *testing.T) {
	req := httptest.NewRequest(http.MethodDelete, "/api/hotels", nil)
	rec := httptest.NewRecorder()
	MethodNotAllowedHandler(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q, want application/json", ct)
	}
	if !strings.Contains(rec.Body.String(), `"code":"method_not_allowed"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestWriteErrorUsesStandardEnvelope(t *testing.T) {
	rec := httptest.NewRecorder()

	WriteError(rec, http.StatusBadRequest, "validation_error", "checkOutDate must be after checkInDate")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("content type = %q, want application/json", got)
	}

	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Error.Code != "validation_error" {
		t.Fatalf("code = %q", body.Error.Code)
	}
	if body.Error.Message != "checkOutDate must be after checkInDate" {
		t.Fatalf("message = %q", body.Error.Message)
	}
}
