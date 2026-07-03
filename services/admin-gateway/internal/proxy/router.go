package proxy

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Targets struct {
	AnalyticsServiceURL string
	HotelServiceURL     string
}

func RegisterRoutes(r chi.Router, targets Targets, middlewares ...func(http.Handler) http.Handler) {
	analyticsProxy := reverseProxy(mustParseURL(targets.AnalyticsServiceURL), rewriteAPIAnalytics)
	hotelProxy := reverseProxy(mustParseURL(targets.HotelServiceURL), nil)

	r.NotFound(httpjson.NotFoundHandler)
	r.MethodNotAllowed(httpjson.MethodNotAllowedHandler)

	r.Group(func(r chi.Router) {
		r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
		for _, applyMiddleware := range middlewares {
			r.Use(applyMiddleware)
		}

		registerPrefix(r, "/api/analytics", analyticsProxy)
		registerPrefix(r, "/api/hotels", hotelProxy)
		registerPrefix(r, "/api/rooms", hotelProxy)
	})
}

func registerPrefix(r chi.Router, prefix string, handler http.Handler) {
	r.Handle(prefix, handler)
	r.Handle(prefix+"/*", handler)
}

func reverseProxy(target *url.URL, rewrite func(*http.Request)) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.Out.Host = r.In.Host
			r.SetXForwarded()
			if rewrite != nil {
				rewrite(r.Out)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.Error("proxy request failed", "target", target.String(), "path", r.URL.Path, "error", err)
			httpjson.WriteError(w, http.StatusBadGateway, "bad_gateway", "upstream service unavailable")
		},
	}
	return proxy
}

func rewriteAPIAnalytics(r *http.Request) {
	suffix := strings.TrimPrefix(r.URL.Path, "/api/analytics")
	if suffix == "" {
		r.URL.Path = "/analytics"
		return
	}
	r.URL.Path = "/analytics" + suffix
}

func mustParseURL(raw string) *url.URL {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		panic("invalid upstream service URL: " + raw)
	}
	return parsed
}
