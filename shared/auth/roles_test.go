package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func fakeJWT(t *testing.T, sub string, roles []string) string {
	t.Helper()
	payload := map[string]any{"sub": sub}
	if roles != nil {
		payload["realm_access"] = map[string]any{"roles": roles}
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return "header." + base64.RawURLEncoding.EncodeToString(encoded) + ".signature"
}

func TestParsePrincipalExtractsSubjectAndRoles(t *testing.T) {
	token := fakeJWT(t, "alice-sub", []string{"offline_access", "customer"})

	principal, err := parsePrincipal(token)
	if err != nil {
		t.Fatalf("parsePrincipal: %v", err)
	}
	if principal.Subject != "alice-sub" {
		t.Fatalf("Subject = %q", principal.Subject)
	}
	if !principal.HasRole("customer") || principal.HasRole("admin") {
		t.Fatalf("Roles = %v", principal.Roles)
	}
}

func TestParsePrincipalWithoutRealmAccess(t *testing.T) {
	token := fakeJWT(t, "bob-sub", nil)

	principal, err := parsePrincipal(token)
	if err != nil {
		t.Fatalf("parsePrincipal: %v", err)
	}
	if principal.Subject != "bob-sub" {
		t.Fatalf("Subject = %q", principal.Subject)
	}
	if len(principal.Roles) != 0 {
		t.Fatalf("Roles = %v, want empty", principal.Roles)
	}
}

func TestParsePrincipalRejectsMalformed(t *testing.T) {
	if _, err := parsePrincipal("not-a-jwt"); err == nil {
		t.Fatal("parsePrincipal should reject a non-JWT string")
	}
}

func TestRequireRoleAllowsWhenRolePresent(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req = req.WithContext(WithPrincipal(req.Context(), Principal{Subject: "alice", Roles: []string{"customer"}}))

	ran := false
	RequireRole("customer")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ran = true
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent || !ran {
		t.Fatalf("status = %d, ran = %v", rec.Code, ran)
	}
}

func TestRequireRoleForbidsWhenRoleMissing(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)
	req = req.WithContext(WithPrincipal(req.Context(), Principal{Subject: "alice", Roles: []string{"admin"}}))

	RequireRole("customer")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler must not run without the required role")
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestRequireRoleUnauthorizedWithoutPrincipal(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/hotels", nil)

	RequireRole("customer")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler must not run without a principal")
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestPrincipalFromContextMissing(t *testing.T) {
	if _, ok := PrincipalFromContext(context.Background()); ok {
		t.Fatal("PrincipalFromContext should report ok=false when absent")
	}
}
