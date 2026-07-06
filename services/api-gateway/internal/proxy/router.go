package proxy

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Targets struct {
	HotelServiceURL      string
	BookingServiceURL    string
	GuestScoreServiceURL string
}

func RegisterRoutes(r chi.Router, targets Targets, middlewares ...func(http.Handler) http.Handler) {
	hotelProxy := reverseProxy(mustParseURL(targets.HotelServiceURL))
	bookingProxy := reverseProxy(mustParseURL(targets.BookingServiceURL))
	guestScoreProxy := reverseProxy(mustParseURL(targets.GuestScoreServiceURL))

	r.NotFound(httpjson.NotFoundHandler)
	r.MethodNotAllowed(httpjson.MethodNotAllowedHandler)

	r.Group(func(r chi.Router) {
		r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
		for _, applyMiddleware := range middlewares {
			r.Use(applyMiddleware)
		}

		registerPrefix(r, "/api/hotels", hotelProxy)
		registerPrefix(r, "/api/rooms", hotelProxy)
		registerPrefix(r, "/api/bookings", bookingProxy)
		registerPrefix(r, "/guest-score", guestScoreProxy)
	})
}

func registerPrefix(r chi.Router, prefix string, handler http.Handler) {
	r.Handle(prefix, handler)
	r.Handle(prefix+"/*", handler)
}

func reverseProxy(target *url.URL) http.Handler {
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		slog.Error("proxy request failed", "target", target.String(), "path", r.URL.Path, "error", err)
		httpjson.WriteError(w, http.StatusBadGateway, "bad_gateway", "upstream service unavailable")
	}
	return proxy
}

func mustParseURL(raw string) *url.URL {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		panic("invalid upstream service URL: " + raw)
	}
	return parsed
}
