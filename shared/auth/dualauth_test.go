package auth_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
)

func TestRequireUserRoutesValidBearerToUpstream(t *testing.T) {
	issuer := newTestIssuer(t)
	bearer := newAuthenticator(t, gatewayauth.Config{IssuerURL: issuer.URL, Audience: "shop-web"})
	browser := newBrowserAuthenticator(t, newLoginServer(t), gatewayauth.NewInMemorySessionStore())

	token := issuer.token(t, tokenClaims{
		Issuer:          issuer.URL,
		Subject:         "alice-sub",
		Audience:        "account",
		AuthorizedParty: "shop-web",
		Expiry:          time.Now().Add(time.Hour).Unix(),
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	ran := false
	gatewayauth.RequireUser(bearer, browser)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ran = true
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}
	if !ran {
		t.Fatal("upstream handler did not run for a valid bearer token")
	}
}

func TestRequireUserRejectsInvalidBearer(t *testing.T) {
	issuer := newTestIssuer(t)
	bearer := newAuthenticator(t, gatewayauth.Config{IssuerURL: issuer.URL, Audience: "shop-web"})
	browser := newBrowserAuthenticator(t, newLoginServer(t), gatewayauth.NewInMemorySessionStore())

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req.Header.Set("Authorization", "Bearer not-a-real-token")

	gatewayauth.RequireUser(bearer, browser)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("upstream handler must not run for an invalid bearer token")
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestRequireUserUsesCookieWhenNoBearer(t *testing.T) {
	issuer := newTestIssuer(t)
	bearer := newAuthenticator(t, gatewayauth.Config{IssuerURL: issuer.URL, Audience: "shop-web"})
	store := gatewayauth.NewInMemorySessionStore()
	id, _ := store.Create(gatewayauth.Session{AccessToken: "cookie-at", AccessExpiry: time.Now().Add(time.Hour)})
	browser := newBrowserAuthenticator(t, newLoginServer(t), store)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req.AddCookie(&http.Cookie{Name: "gw_session", Value: id})

	var seen string
	gatewayauth.RequireUser(bearer, browser)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if seen != "Bearer cookie-at" {
		t.Fatalf("upstream Authorization = %q, want Bearer cookie-at", seen)
	}
}

func TestUserPlanePolicyAllowsCustomer(t *testing.T) {
	status := userPlaneStatus(t, []string{"offline_access", "customer"})
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 for a customer token", status)
	}
}

func TestUserPlanePolicyForbidsNonCustomer(t *testing.T) {
	status := userPlaneStatus(t, []string{"offline_access"})
	if status != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 for a token without the customer role", status)
	}
}

func userPlaneStatus(t *testing.T, roles []string) int {
	t.Helper()
	issuer := newTestIssuer(t)
	bearer := newAuthenticator(t, gatewayauth.Config{IssuerURL: issuer.URL, Audience: "shop-web"})
	browser := newBrowserAuthenticator(t, newLoginServer(t), gatewayauth.NewInMemorySessionStore())

	token := issuer.token(t, tokenClaims{
		Issuer:          issuer.URL,
		Subject:         "alice-sub",
		Audience:        "account",
		AuthorizedParty: "shop-web",
		RealmAccess:     &realmAccessClaim{Roles: roles},
		Expiry:          time.Now().Add(time.Hour).Unix(),
	})

	policy := func(next http.Handler) http.Handler {
		return gatewayauth.RequireUser(bearer, browser)(gatewayauth.RequireRole("customer")(next))
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	policy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	return rec.Code
}

func TestRequireUserChallengesWhenNoBearerNoSession(t *testing.T) {
	issuer := newTestIssuer(t)
	bearer := newAuthenticator(t, gatewayauth.Config{IssuerURL: issuer.URL, Audience: "shop-web"})
	ls := newLoginServer(t)
	browser := newBrowserAuthenticator(t, ls, gatewayauth.NewInMemorySessionStore())

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)

	gatewayauth.RequireUser(bearer, browser)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("upstream handler must not run without authentication")
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	loc, _ := url.Parse(rec.Result().Header.Get("Location"))
	if loc.Host != mustHost(t, ls.URL) {
		t.Fatalf("challenge Location host = %q, want %q", loc.Host, mustHost(t, ls.URL))
	}
}
