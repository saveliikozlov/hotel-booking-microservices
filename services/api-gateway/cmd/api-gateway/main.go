package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/api-gateway/internal/config"
	gatewayproxy "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/api-gateway/internal/proxy"
	gatewayratelimit "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/api-gateway/internal/ratelimit"
	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"
	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	meterProvider, err := newGatewayMeterProvider(ctx)
	if err != nil {
		logger.Error("metrics setup error", "error", err)
		os.Exit(1)
	}
	otel.SetMeterProvider(meterProvider)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config error", "error", err)
		os.Exit(1)
	}

	bearer, err := gatewayauth.NewBearerAuthenticator(ctx, gatewayauth.Config{
		IssuerURL:                     cfg.OIDCIssuerURL,
		Audience:                      cfg.OIDCAudience,
		BackchannelInsecureSkipVerify: cfg.OIDCBackchannelInsecureSkipVerify,
	}, logger)
	if err != nil {
		logger.Error("auth setup error", "error", err)
		os.Exit(1)
	}

	browser, err := gatewayauth.NewBrowserAuthenticator(ctx, gatewayauth.BrowserConfig{
		IssuerURL:                     cfg.OIDCIssuerURL,
		ClientID:                      cfg.OIDCClientID,
		ClientSecret:                  cfg.OIDCClientSecret,
		RedirectURL:                   cfg.RedirectURL(),
		BackchannelInsecureSkipVerify: cfg.OIDCBackchannelInsecureSkipVerify,
	}, gatewayauth.NewInMemorySessionStore(), logger)
	if err != nil {
		logger.Error("browser auth setup error", "error", err)
		os.Exit(1)
	}
	rateLimitStore, redisClient, err := gatewayratelimit.NewRedisStore(cfg.RedisAddress, cfg.RedisPassword)
	if err != nil {
		logger.Error("rate-limit store setup error", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			logger.Error("redis client close error", "error", err)
		}
	}()

	router := chi.NewRouter()
	router.Use(gatewayHTTPMiddleware())
	router.Get("/login", func(w http.ResponseWriter, r *http.Request) {
		browser.Challenge(w, r, "/")
	})
	router.Get("/signin-oidc", browser.Callback)
	router.Get("/logout", browser.Logout)
	gatewayproxy.RegisterRoutes(router, gatewayproxy.Targets{
		HotelServiceURL:      cfg.HotelServiceURL,
		BookingServiceURL:    cfg.BookingServiceURL,
		GuestScoreServiceURL: cfg.GuestScoreServiceURL,
	},
		gatewayauth.RequireUser(bearer, browser),
		gatewayauth.RequireRole("customer"),
		gatewayratelimit.New(rateLimitStore, cfg.RateLimit, logger),
	)

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	managementSrv := &http.Server{
		Addr:              cfg.ManagementAddr(),
		Handler:           health.NewHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("api-gateway listening", "addr", cfg.Addr())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()
	go func() {
		logger.Info("api-gateway management listening", "addr", cfg.ManagementAddr())
		if err := managementSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("management server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("api-gateway shutting down",
		"public_timeout", publicShutdownTimeout,
		"management_timeout", managementShutdownTimeout,
	)
	if err := shutdownHTTPServer(srv, publicShutdownTimeout); err != nil {
		logger.Error("shutdown error", "error", err)
	}
	metricsShutdownDone := make(chan error, 1)
	go func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), managementShutdownTimeout)
		defer cancel()
		metricsShutdownDone <- meterProvider.Shutdown(shutdownCtx)
	}()
	if err := shutdownHTTPServer(managementSrv, managementShutdownTimeout); err != nil {
		logger.Error("management shutdown error", "error", err)
	}
	if err := <-metricsShutdownDone; err != nil {
		logger.Error("metrics shutdown error", "error", err)
	}
}
