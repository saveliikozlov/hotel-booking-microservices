package auth

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const pendingLoginTTL = 10 * time.Minute

type BrowserConfig struct {
	IssuerURL                     string
	ClientID                      string
	ClientSecret                  string
	RedirectURL                   string
	Scopes                        []string
	BackchannelInsecureSkipVerify bool
}

type BrowserAuthenticator struct {
	oauth2Config *oauth2.Config
	verifier     *oidc.IDTokenVerifier
	store        SessionStore
	httpClient   *http.Client
	pending      *pendingLogins
	logger       *slog.Logger
}

func NewBrowserAuthenticator(ctx context.Context, cfg BrowserConfig, store SessionStore, logger *slog.Logger) (*BrowserAuthenticator, error) {
	if strings.TrimSpace(cfg.IssuerURL) == "" {
		return nil, fmt.Errorf("OIDC issuer URL is required")
	}
	if strings.TrimSpace(cfg.ClientID) == "" {
		return nil, fmt.Errorf("OIDC client ID is required")
	}
	if strings.TrimSpace(cfg.ClientSecret) == "" {
		return nil, fmt.Errorf("OIDC client secret is required")
	}
	if strings.TrimSpace(cfg.RedirectURL) == "" {
		return nil, fmt.Errorf("OIDC redirect URL is required")
	}
	if store == nil {
		return nil, fmt.Errorf("session store is required")
	}
	if logger == nil {
		logger = slog.Default()
	}

	var httpClient *http.Client
	if cfg.BackchannelInsecureSkipVerify {
		httpClient = insecureBackchannelClient()
		ctx = oidc.ClientContext(ctx, httpClient)
	}

	provider, err := oidc.NewProvider(ctx, cfg.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("discover OIDC provider: %w", err)
	}

	scopes := cfg.Scopes
	if len(scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "offline_access", "profile", "email"}
	}

	return &BrowserAuthenticator{
		oauth2Config: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  cfg.RedirectURL,
			Scopes:       scopes,
		},
		verifier:   provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
		store:      store,
		httpClient: httpClient,
		pending:    newPendingLogins(pendingLoginTTL),
		logger:     logger,
	}, nil
}

func (a *BrowserAuthenticator) Challenge(w http.ResponseWriter, r *http.Request, returnTo string) {
	state, err := randomToken(32)
	if err != nil {
		a.logger.Error("generate login state", "error", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "could not start login")
		return
	}
	verifier := oauth2.GenerateVerifier()
	a.pending.add(state, verifier, sanitizeReturnTo(returnTo))
	authURL := a.oauth2Config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (a *BrowserAuthenticator) Callback(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	state := query.Get("state")
	code := query.Get("code")

	pending, ok := a.pending.take(state)
	if !ok {
		a.logger.Warn("login callback with unknown state")
		httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "invalid or expired login state")
		return
	}

	ctx := r.Context()
	if a.httpClient != nil {
		ctx = oidc.ClientContext(ctx, a.httpClient)
		ctx = context.WithValue(ctx, oauth2.HTTPClient, a.httpClient)
	}

	token, err := a.oauth2Config.Exchange(ctx, code, oauth2.VerifierOption(pending.verifier))
	if err != nil {
		a.logger.Warn("token exchange failed", "error", err)
		httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "token exchange failed")
		return
	}

	rawIDToken, _ := token.Extra("id_token").(string)
	if rawIDToken == "" {
		a.logger.Warn("token response missing id_token")
		httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "missing id token")
		return
	}
	idToken, err := a.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		a.logger.Warn("id token rejected", "error", err)
		httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "invalid id token")
		return
	}

	id, err := a.store.Create(Session{
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		Subject:      idToken.Subject,
		AccessExpiry: token.Expiry,
	})
	if err != nil {
		a.logger.Error("create session", "error", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "could not persist session")
		return
	}

	setSessionCookie(w, id)
	a.logger.Info("browser session established", "subject", idToken.Subject)
	http.Redirect(w, r, pending.returnTo, http.StatusFound)
}

func (a *BrowserAuthenticator) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		a.store.Delete(cookie.Value)
	}
	clearSessionCookie(w)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (a *BrowserAuthenticator) CookieMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			a.Challenge(w, r, r.URL.RequestURI())
			return
		}
		session, ok := a.store.Get(cookie.Value)
		if !ok {
			a.Challenge(w, r, r.URL.RequestURI())
			return
		}
		if !session.AccessExpiry.IsZero() && time.Now().After(session.AccessExpiry) {
			a.store.Delete(cookie.Value)
			clearSessionCookie(w)
			a.Challenge(w, r, r.URL.RequestURI())
			return
		}
		r.Header.Set("Authorization", "Bearer "+session.AccessToken)
		ctx := r.Context()
		if principal, err := parsePrincipal(session.AccessToken); err == nil {
			ctx = WithPrincipal(ctx, principal)
		}
		a.logger.Info("cookie request forwarded with bearer token", "path", r.URL.Path, "subject", session.Subject)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type pendingLogin struct {
	verifier string
	returnTo string
	created  time.Time
}

type pendingLogins struct {
	mu  sync.Mutex
	m   map[string]pendingLogin
	ttl time.Duration
}

func newPendingLogins(ttl time.Duration) *pendingLogins {
	return &pendingLogins{m: make(map[string]pendingLogin), ttl: ttl}
}

func (p *pendingLogins) add(state, verifier, returnTo string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pruneLocked()
	p.m[state] = pendingLogin{verifier: verifier, returnTo: returnTo, created: time.Now()}
}

func (p *pendingLogins) take(state string) (pendingLogin, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pending, ok := p.m[state]
	if !ok {
		return pendingLogin{}, false
	}
	delete(p.m, state)
	if time.Since(pending.created) > p.ttl {
		return pendingLogin{}, false
	}
	return pending, true
}

func (p *pendingLogins) pruneLocked() {
	for state, pending := range p.m {
		if time.Since(pending.created) > p.ttl {
			delete(p.m, state)
		}
	}
}
