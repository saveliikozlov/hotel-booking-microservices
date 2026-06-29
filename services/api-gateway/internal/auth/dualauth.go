package auth

import "net/http"

func RequireUser(bearer *BearerAuthenticator, browser *BrowserAuthenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		bearerChain := bearer.Middleware(next)
		cookieChain := browser.CookieMiddleware(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := bearerToken(r.Header.Get("Authorization")); ok {
				bearerChain.ServeHTTP(w, r)
				return
			}
			cookieChain.ServeHTTP(w, r)
		})
	}
}
