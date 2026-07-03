package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
)

func TestBrowserChallengeRedirectsToAuthorize(t *testing.T) {
	ls := newLoginServer(t)
	a := newBrowserAuthenticator(t, ls, gatewayauth.NewInMemorySessionStore())

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	a.Challenge(rec, req, "/api/hotels")

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	loc, err := url.Parse(rec.Result().Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse Location: %v", err)
	}
	q := loc.Query()
	if q.Get("response_type") != "code" {
		t.Fatalf("response_type = %q", q.Get("response_type"))
	}
	if q.Get("client_id") != "shop-web" {
		t.Fatalf("client_id = %q", q.Get("client_id"))
	}
	if q.Get("redirect_uri") != "https://gw.example/signin-oidc" {
		t.Fatalf("redirect_uri = %q", q.Get("redirect_uri"))
	}
	if scope := q.Get("scope"); !strings.Contains(scope, "openid") || !strings.Contains(scope, "offline_access") {
		t.Fatalf("scope = %q", scope)
	}
	if q.Get("code_challenge") == "" {
		t.Fatal("code_challenge missing")
	}
	if q.Get("code_challenge_method") != "S256" {
		t.Fatalf("code_challenge_method = %q", q.Get("code_challenge_method"))
	}
	if q.Get("state") == "" {
		t.Fatal("state missing")
	}
}

func TestBrowserCallbackEstablishesSession(t *testing.T) {
	ls := newLoginServer(t)
	store := gatewayauth.NewInMemorySessionStore()
	a := newBrowserAuthenticator(t, ls, store)

	state := startLogin(t, a, "/api/bookings/789")

	cbRec := httptest.NewRecorder()
	cbReq := httptest.NewRequest(http.MethodGet, "/signin-oidc?code=auth-code&state="+state, nil)
	a.Callback(cbRec, cbReq)

	if cbRec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302; body = %s", cbRec.Code, cbRec.Body.String())
	}
	if loc := cbRec.Result().Header.Get("Location"); loc != "/api/bookings/789" {
		t.Fatalf("Location = %q, want /api/bookings/789", loc)
	}

	cookie := sessionCookieFrom(t, cbRec.Result())
	sess, ok := store.Get(cookie.Value)
	if !ok {
		t.Fatal("no session stored for the cookie")
	}
	if sess.AccessToken != ls.accessToken {
		t.Fatalf("AccessToken = %q, want %q", sess.AccessToken, ls.accessToken)
	}
	if sess.RefreshToken != ls.refreshToken {
		t.Fatalf("RefreshToken = %q, want %q", sess.RefreshToken, ls.refreshToken)
	}
	if sess.Subject != ls.subject {
		t.Fatalf("Subject = %q, want %q", sess.Subject, ls.subject)
	}
	if !cookie.HttpOnly || !cookie.Secure {
		t.Fatal("session cookie must be HttpOnly and Secure")
	}
}

func TestBrowserCallbackRejectsUnknownState(t *testing.T) {
	ls := newLoginServer(t)
	a := newBrowserAuthenticator(t, ls, gatewayauth.NewInMemorySessionStore())

	cbRec := httptest.NewRecorder()
	cbReq := httptest.NewRequest(http.MethodGet, "/signin-oidc?code=auth-code&state=forged", nil)
	a.Callback(cbRec, cbReq)

	if cbRec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", cbRec.Code)
	}
	if len(cbRec.Result().Cookies()) != 0 {
		t.Fatal("no cookie should be set for a rejected callback")
	}
}

func TestCookieMiddlewareInjectsBearerForValidSession(t *testing.T) {
	ls := newLoginServer(t)
	store := gatewayauth.NewInMemorySessionStore()
	id, _ := store.Create(gatewayauth.Session{AccessToken: "at-xyz", AccessExpiry: time.Now().Add(time.Hour)})
	a := newBrowserAuthenticator(t, ls, store)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req.AddCookie(&http.Cookie{Name: "gw_session", Value: id})

	var seen string
	a.CookieMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if seen != "Bearer at-xyz" {
		t.Fatalf("upstream Authorization = %q, want Bearer at-xyz", seen)
	}
}

func TestCookieMiddlewareChallengesWhenNoSession(t *testing.T) {
	ls := newLoginServer(t)
	a := newBrowserAuthenticator(t, ls, gatewayauth.NewInMemorySessionStore())

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)

	a.CookieMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler must not run without a session")
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	loc, _ := url.Parse(rec.Result().Header.Get("Location"))
	if loc.Host != mustHost(t, ls.URL) {
		t.Fatalf("challenge Location host = %q, want %q", loc.Host, mustHost(t, ls.URL))
	}
}

func TestCookieMiddlewareChallengesWhenSessionExpired(t *testing.T) {
	ls := newLoginServer(t)
	store := gatewayauth.NewInMemorySessionStore()
	id, _ := store.Create(gatewayauth.Session{AccessToken: "stale", AccessExpiry: time.Now().Add(-time.Hour)})
	a := newBrowserAuthenticator(t, ls, store)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req.AddCookie(&http.Cookie{Name: "gw_session", Value: id})

	a.CookieMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler must not run for an expired session")
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	if _, ok := store.Get(id); ok {
		t.Fatal("expired session should have been deleted")
	}
}

func TestCookieMiddlewarePopulatesPrincipal(t *testing.T) {
	ls := newLoginServer(t)
	store := gatewayauth.NewInMemorySessionStore()
	accessToken := accessTokenWithRoles(t, "alice-sub", []string{"customer"})
	id, _ := store.Create(gatewayauth.Session{AccessToken: accessToken, AccessExpiry: time.Now().Add(time.Hour)})
	a := newBrowserAuthenticator(t, ls, store)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req.AddCookie(&http.Cookie{Name: "gw_session", Value: id})

	var principal gatewayauth.Principal
	var ok bool
	a.CookieMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok = gatewayauth.PrincipalFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if !ok {
		t.Fatal("no principal in context for the cookie session")
	}
	if principal.Subject != "alice-sub" || !principal.HasRole("customer") {
		t.Fatalf("principal = %+v", principal)
	}
}

// --- helpers ---

func accessTokenWithRoles(t *testing.T, sub string, roles []string) string {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"sub":          sub,
		"realm_access": map[string]any{"roles": roles},
	})
	if err != nil {
		t.Fatalf("marshal access token payload: %v", err)
	}
	return "header." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
}

func startLogin(t *testing.T, a *gatewayauth.BrowserAuthenticator, returnTo string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, returnTo, nil)
	a.Challenge(rec, req, returnTo)
	loc, err := url.Parse(rec.Result().Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse challenge Location: %v", err)
	}
	state := loc.Query().Get("state")
	if state == "" {
		t.Fatal("challenge produced no state")
	}
	return state
}

func sessionCookieFrom(t *testing.T, resp *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == "gw_session" {
			return c
		}
	}
	t.Fatal("no gw_session cookie set")
	return nil
}

func mustHost(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse %q: %v", raw, err)
	}
	return u.Host
}

func newBrowserAuthenticator(t *testing.T, ls *loginServer, store gatewayauth.SessionStore) *gatewayauth.BrowserAuthenticator {
	t.Helper()
	a, err := gatewayauth.NewBrowserAuthenticator(context.Background(), gatewayauth.BrowserConfig{
		IssuerURL:    ls.URL,
		ClientID:     "shop-web",
		ClientSecret: "test-secret",
		RedirectURL:  "https://gw.example/signin-oidc",
		Scopes:       []string{"openid", "offline_access", "profile", "email"},
	}, store, slog.New(slog.NewTextHandler(&strings.Builder{}, nil)))
	if err != nil {
		t.Fatalf("NewBrowserAuthenticator: %v", err)
	}
	return a
}

type loginServer struct {
	URL          string
	server       *httptest.Server
	key          *rsa.PrivateKey
	keyID        string
	accessToken  string
	refreshToken string
	subject      string
}

func newLoginServer(t *testing.T) *loginServer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}
	ls := &loginServer{
		key:          key,
		keyID:        "login-key",
		accessToken:  "access-token-123",
		refreshToken: "refresh-token-123",
		subject:      "alice-sub",
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"issuer":                 ls.URL,
			"authorization_endpoint": ls.URL + "/auth",
			"token_endpoint":         ls.URL + "/token",
			"jwks_uri":               ls.URL + "/keys",
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{"keys": []map[string]string{jwkFor(ls.key, ls.keyID)}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		idToken := signToken(t, ls.key, ls.keyID, tokenClaims{
			Issuer:   ls.URL,
			Subject:  ls.subject,
			Audience: "shop-web",
			Expiry:   time.Now().Add(time.Hour).Unix(),
		})
		writeJSON(t, w, map[string]any{
			"access_token":  ls.accessToken,
			"refresh_token": ls.refreshToken,
			"id_token":      idToken,
			"token_type":    "Bearer",
			"expires_in":    3600,
		})
	})

	ls.server = httptest.NewServer(mux)
	ls.URL = ls.server.URL
	t.Cleanup(ls.server.Close)
	return ls
}

func jwkFor(key *rsa.PrivateKey, kid string) map[string]string {
	return map[string]string{
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"kid": kid,
		"n":   base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes()),
	}
}
