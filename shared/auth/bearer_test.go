package auth_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
)

func TestBearerAuthenticatorAcceptsValidToken(t *testing.T) {
	issuer := newTestIssuer(t)
	authenticator := newAuthenticator(t, gatewayauth.Config{
		IssuerURL: issuer.URL,
		Audience:  "shop-web",
	})
	token := issuer.token(t, tokenClaims{
		Issuer:          issuer.URL,
		Subject:         "alice-sub",
		Audience:        "account",
		AuthorizedParty: "shop-web",
		Expiry:          time.Now().Add(time.Hour).Unix(),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	authenticator.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			t.Fatalf("Authorization header = %q", got)
		}
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestBearerAuthenticatorRejectsInvalidRequests(t *testing.T) {
	issuer := newTestIssuer(t)
	authenticator := newAuthenticator(t, gatewayauth.Config{
		IssuerURL: issuer.URL,
		Audience:  "shop-web",
	})
	validClaims := tokenClaims{
		Issuer:          issuer.URL,
		Subject:         "alice-sub",
		Audience:        "account",
		AuthorizedParty: "shop-web",
		Expiry:          time.Now().Add(time.Hour).Unix(),
	}

	tests := []struct {
		name   string
		header string
	}{
		{name: "missing header", header: ""},
		{name: "malformed header", header: "Basic abc"},
		{name: "empty bearer", header: "Bearer "},
		{name: "wrong issuer", header: "Bearer " + issuer.token(t, tokenClaims{
			Issuer:          issuer.URL + "/other",
			Subject:         "alice-sub",
			Audience:        "account",
			AuthorizedParty: "shop-web",
			Expiry:          time.Now().Add(time.Hour).Unix(),
		})},
		{name: "wrong client", header: "Bearer " + issuer.token(t, tokenClaims{
			Issuer:          issuer.URL,
			Subject:         "alice-sub",
			Audience:        "account",
			AuthorizedParty: "admin-web",
			Expiry:          time.Now().Add(time.Hour).Unix(),
		})},
		{name: "expired", header: "Bearer " + issuer.token(t, tokenClaims{
			Issuer:          issuer.URL,
			Subject:         "alice-sub",
			Audience:        "account",
			AuthorizedParty: "shop-web",
			Expiry:          time.Now().Add(-time.Hour).Unix(),
		})},
		{name: "bad signature", header: "Bearer " + issuer.tokenWithDifferentKey(t, validClaims)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()

			authenticator.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Fatal("next handler should not run")
			})).ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401; body = %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestBearerAuthenticatorSupportsSelfSignedBackchannelWhenConfigured(t *testing.T) {
	issuer := newTestTLSIssuer(t)
	authenticator := newAuthenticator(t, gatewayauth.Config{
		IssuerURL:                     issuer.URL,
		Audience:                      "shop-web",
		BackchannelInsecureSkipVerify: true,
	})
	token := issuer.token(t, tokenClaims{
		Issuer:          issuer.URL,
		Subject:         "alice-sub",
		Audience:        "account",
		AuthorizedParty: "shop-web",
		Expiry:          time.Now().Add(time.Hour).Unix(),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	authenticator.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestBearerAuthenticatorRejectsSelfSignedBackchannelByDefault(t *testing.T) {
	issuer := newTestTLSIssuer(t)

	_, err := gatewayauth.NewBearerAuthenticator(context.Background(), gatewayauth.Config{
		IssuerURL: issuer.URL,
		Audience:  "shop-web",
	}, slog.New(slog.NewTextHandler(&strings.Builder{}, nil)))
	if err == nil {
		t.Fatal("NewBearerAuthenticator should reject self-signed issuer without the dev flag")
	}
}

func TestBearerAuthenticatorRejectsMissingConfig(t *testing.T) {
	if _, err := gatewayauth.NewBearerAuthenticator(context.Background(), gatewayauth.Config{
		Audience: "shop-web",
	}, slog.Default()); err == nil {
		t.Fatal("NewBearerAuthenticator should reject missing issuer")
	}
	if _, err := gatewayauth.NewBearerAuthenticator(context.Background(), gatewayauth.Config{
		IssuerURL: "http://issuer.example",
	}, slog.Default()); err == nil {
		t.Fatal("NewBearerAuthenticator should reject missing audience")
	}
}

func TestBearerAuthenticatorPopulatesPrincipal(t *testing.T) {
	issuer := newTestIssuer(t)
	authenticator := newAuthenticator(t, gatewayauth.Config{IssuerURL: issuer.URL, Audience: "shop-web"})
	token := issuer.token(t, tokenClaims{
		Issuer:          issuer.URL,
		Subject:         "alice-sub",
		Audience:        "account",
		AuthorizedParty: "shop-web",
		RealmAccess:     &realmAccessClaim{Roles: []string{"offline_access", "customer"}},
		Expiry:          time.Now().Add(time.Hour).Unix(),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()

	var principal gatewayauth.Principal
	var ok bool
	authenticator.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok = gatewayauth.PrincipalFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if !ok {
		t.Fatal("no principal in context")
	}
	if principal.Subject != "alice-sub" {
		t.Fatalf("Subject = %q", principal.Subject)
	}
	if !principal.HasRole("customer") {
		t.Fatalf("Roles = %v, want customer", principal.Roles)
	}
}

func newAuthenticator(t *testing.T, cfg gatewayauth.Config) *gatewayauth.BearerAuthenticator {
	t.Helper()
	authenticator, err := gatewayauth.NewBearerAuthenticator(context.Background(), cfg, slog.New(slog.NewTextHandler(&strings.Builder{}, nil)))
	if err != nil {
		t.Fatalf("NewBearerAuthenticator: %v", err)
	}
	return authenticator
}

type testIssuer struct {
	URL string

	server *httptest.Server
	key    *rsa.PrivateKey
	keyID  string
}

func newTestIssuer(t *testing.T) *testIssuer {
	t.Helper()
	return newTestIssuerWithServer(t, false)
}

func newTestTLSIssuer(t *testing.T) *testIssuer {
	t.Helper()
	return newTestIssuerWithServer(t, true)
}

func newTestIssuerWithServer(t *testing.T, useTLS bool) *testIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}

	issuer := &testIssuer{key: key, keyID: "test-key"}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"issuer":   issuer.URL,
			"jwks_uri": issuer.URL + "/keys",
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"keys": []map[string]string{issuer.jwk()},
		})
	})
	if useTLS {
		issuer.server = httptest.NewTLSServer(mux)
	} else {
		issuer.server = httptest.NewServer(mux)
	}
	issuer.URL = issuer.server.URL
	t.Cleanup(issuer.server.Close)
	return issuer
}

func (i *testIssuer) token(t *testing.T, claims tokenClaims) string {
	t.Helper()
	return signToken(t, i.key, i.keyID, claims)
}

func (i *testIssuer) tokenWithDifferentKey(t *testing.T, claims tokenClaims) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate different RSA key: %v", err)
	}
	return signToken(t, key, i.keyID, claims)
}

func (i *testIssuer) jwk() map[string]string {
	return map[string]string{
		"kty": "RSA",
		"use": "sig",
		"alg": "RS256",
		"kid": i.keyID,
		"n":   base64.RawURLEncoding.EncodeToString(i.key.PublicKey.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(i.key.PublicKey.E)).Bytes()),
	}
}

type tokenClaims struct {
	Issuer          string            `json:"iss"`
	Subject         string            `json:"sub"`
	Audience        string            `json:"aud"`
	AuthorizedParty string            `json:"azp,omitempty"`
	RealmAccess     *realmAccessClaim `json:"realm_access,omitempty"`
	Expiry          int64             `json:"exp"`
}

type realmAccessClaim struct {
	Roles []string `json:"roles"`
}

func signToken(t *testing.T, key *rsa.PrivateKey, keyID string, claims tokenClaims) string {
	t.Helper()
	header := map[string]string{
		"alg": "RS256",
		"kid": keyID,
		"typ": "JWT",
	}
	headerJSON, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Fatalf("encode JSON: %v", err)
	}
}
