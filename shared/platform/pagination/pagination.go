package pagination

import (
	"errors"
	"net/http"
	"strconv"
)

const (
	// DefaultLimit is the page size used when the caller omits the limit parameter.
	DefaultLimit = 100
	// MaxLimit is the largest page size callers may request.
	MaxLimit = 500

	defaultLimit = DefaultLimit
	maxLimit     = MaxLimit
)

type Page struct {
	Limit  int
	Offset int
}

// Parse reads limit and offset from the "limit" and "offset" query parameters.
// Defaults: limit=DefaultLimit (100), offset=0. Maximum limit is MaxLimit (500).
func Parse(r *http.Request) (Page, error) {
	p := Page{Limit: defaultLimit, Offset: 0}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return Page{}, errors.New("limit must be a positive integer")
		}
		if n > maxLimit {
			return Page{}, errors.New("limit must not exceed 500")
		}
		p.Limit = n
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return Page{}, errors.New("offset must be a non-negative integer")
		}
		p.Offset = n
	}
	return p, nil
}
