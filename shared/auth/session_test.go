package auth

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestInMemorySessionStoreCreateAndGet(t *testing.T) {
	store := NewInMemorySessionStore()
	sess := Session{AccessToken: "at", RefreshToken: "rt", Subject: "alice", AccessExpiry: time.Now().Add(time.Hour)}

	id, err := store.Create(sess)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id == "" {
		t.Fatal("Create returned empty id")
	}

	got, ok := store.Get(id)
	if !ok {
		t.Fatal("Get returned ok=false for a created session")
	}
	if got.AccessToken != "at" || got.RefreshToken != "rt" || got.Subject != "alice" {
		t.Fatalf("Get returned %+v", got)
	}
}

func TestInMemorySessionStoreCreateUniqueIDs(t *testing.T) {
	store := NewInMemorySessionStore()
	id1, _ := store.Create(Session{})
	id2, _ := store.Create(Session{})
	if id1 == id2 {
		t.Fatalf("Create returned duplicate ids %q", id1)
	}
}

func TestInMemorySessionStoreGetUnknown(t *testing.T) {
	store := NewInMemorySessionStore()
	if _, ok := store.Get("does-not-exist"); ok {
		t.Fatal("Get returned ok=true for an unknown id")
	}
}

func TestInMemorySessionStoreDelete(t *testing.T) {
	store := NewInMemorySessionStore()
	id, _ := store.Create(Session{AccessToken: "at"})

	store.Delete(id)

	if _, ok := store.Get(id); ok {
		t.Fatal("Get returned ok=true after Delete")
	}
}

func TestSetSessionCookieAttributes(t *testing.T) {
	rec := httptest.NewRecorder()

	setSessionCookie(rec, "abc123")

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	c := cookies[0]
	if c.Name != sessionCookieName {
		t.Fatalf("Name = %q, want %q", c.Name, sessionCookieName)
	}
	if c.Value != "abc123" {
		t.Fatalf("Value = %q", c.Value)
	}
	if !c.HttpOnly {
		t.Fatal("HttpOnly = false, want true")
	}
	if !c.Secure {
		t.Fatal("Secure = false, want true")
	}
	if c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("SameSite = %v, want Lax", c.SameSite)
	}
	if c.Path != "/" {
		t.Fatalf("Path = %q, want /", c.Path)
	}
}

func TestClearSessionCookieExpires(t *testing.T) {
	rec := httptest.NewRecorder()

	clearSessionCookie(rec)

	c := rec.Result().Cookies()[0]
	if c.MaxAge >= 0 {
		t.Fatalf("MaxAge = %d, want < 0", c.MaxAge)
	}
	if !c.HttpOnly || !c.Secure {
		t.Fatal("cleared cookie must remain HttpOnly and Secure")
	}
}

func TestSanitizeReturnTo(t *testing.T) {
	cases := map[string]string{
		"":                      "/",
		"/api/hotels?city=Kyiv": "/api/hotels?city=Kyiv",
		"/api/bookings/789":     "/api/bookings/789",
		"https://evil.com/x":    "/",
		"//evil.com/x":          "/",
		"http://evil":           "/",
		"relative-no-slash":     "/",
	}
	for in, want := range cases {
		if got := sanitizeReturnTo(in); got != want {
			t.Fatalf("sanitizeReturnTo(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRandomTokenUniqueAndDecodes(t *testing.T) {
	a, err := randomToken(32)
	if err != nil {
		t.Fatalf("randomToken: %v", err)
	}
	b, _ := randomToken(32)
	if a == b {
		t.Fatal("randomToken returned identical tokens")
	}
	raw, err := base64.RawURLEncoding.DecodeString(a)
	if err != nil {
		t.Fatalf("token not base64url: %v", err)
	}
	if len(raw) != 32 {
		t.Fatalf("decoded length = %d, want 32", len(raw))
	}
}
