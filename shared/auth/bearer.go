package auth

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/coreos/go-oidc/v3/oidc"
)

type Config struct {
	IssuerURL                     string
	Audience                      string
	BackchannelInsecureSkipVerify bool
}

type BearerAuthenticator struct {
	verifier *oidc.IDTokenVerifier
	clientID string
	logger   *slog.Logger
}

func NewBearerAuthenticator(ctx context.Context, cfg Config, logger *slog.Logger) (*BearerAuthenticator, error) {
	if strings.TrimSpace(cfg.IssuerURL) == "" {
		return nil, fmt.Errorf("OIDC issuer URL is required")
	}
	if strings.TrimSpace(cfg.Audience) == "" {
		return nil, fmt.Errorf("OIDC audience is required")
	}
	if logger == nil {
		logger = slog.Default()
	}

	if cfg.BackchannelInsecureSkipVerify {
		ctx = oidc.ClientContext(ctx, insecureBackchannelClient())
	}

	provider, err := oidc.NewProvider(ctx, cfg.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("discover OIDC provider: %w", err)
	}
	return &BearerAuthenticator{
		verifier: provider.Verifier(&oidc.Config{
			ClientID:          cfg.Audience,
			SkipClientIDCheck: true,
		}),
		clientID: cfg.Audience,
		logger:   logger,
	}, nil
}

func insecureBackchannelClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// #nosec G402 -- The assignment's dev Keycloak ingress uses a self-signed backchannel certificate. Production keeps this flag off.
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	return &http.Client{Transport: transport}
}

func (a *BearerAuthenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "bearer token is required")
			return
		}

		idToken, err := a.verifier.Verify(r.Context(), token)
		if err != nil {
			a.logger.Warn("bearer token rejected", "path", r.URL.Path, "error", err)
			httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "invalid bearer token")
			return
		}
		var claims tokenClientClaims
		if err := idToken.Claims(&claims); err != nil {
			a.logger.Warn("bearer token claims rejected", "path", r.URL.Path, "error", err)
			httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "invalid bearer token")
			return
		}
		if !audienceMatches(idToken.Audience, a.clientID) && claims.AuthorizedParty != a.clientID {
			a.logger.Warn("bearer token client rejected",
				"path", r.URL.Path,
				"audience", idToken.Audience,
				"authorized_party", claims.AuthorizedParty,
			)
			httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "invalid bearer token")
			return
		}

		principal, err := parsePrincipal(token)
		if err != nil {
			a.logger.Warn("bearer token principal rejected", "path", r.URL.Path, "error", err)
			httpjson.WriteError(w, http.StatusUnauthorized, "unauthorized", "invalid bearer token")
			return
		}

		a.logger.Info("bearer request authenticated",
			"path", r.URL.Path,
			"subject", idToken.Subject,
			"audience", idToken.Audience,
			"authorized_party", claims.AuthorizedParty,
		)
		next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), principal)))
	})
}

type tokenClientClaims struct {
	AuthorizedParty string `json:"azp"`
}

func audienceMatches(audiences []string, clientID string) bool {
	for _, audience := range audiences {
		if audience == clientID {
			return true
		}
	}
	return false
}

func bearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(strings.TrimSpace(header), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
		return "", false
	}
	return strings.TrimSpace(token), true
}
