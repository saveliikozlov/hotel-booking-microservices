package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

const maxBackoff = 2 * time.Second

type HTTPHotelClient struct {
	baseURL string
	client  *http.Client
}

type HTTPGuestClient struct {
	baseURL string
	client  *http.Client
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &correlationTransport{
			base: otelhttp.NewTransport(http.DefaultTransport),
		},
	}
}

func NewHTTPHotelClient(baseURL string) *HTTPHotelClient {
	return &HTTPHotelClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  newHTTPClient(),
	}
}

func NewHTTPGuestClient(baseURL string) *HTTPGuestClient {
	return &HTTPGuestClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  newHTTPClient(),
	}
}

type correlationTransport struct {
	base http.RoundTripper
}

func (t *correlationTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if id := correlation.IDFromContext(req.Context()); id != "" {
		req = req.Clone(req.Context())
		req.Header.Set("X-Correlation-Id", id)
	}
	return t.base.RoundTrip(req)
}

func (c *HTTPHotelClient) GetRoom(ctx context.Context, id uuid.UUID) (app.RoomDetails, error) {
	resp, err := doWithRetry(ctx, c.client, http.MethodGet, c.baseURL+"/api/rooms/"+id.String(), nil)
	if err != nil {
		return app.RoomDetails{}, err
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			correlation.Logger(ctx).WarnContext(ctx, "close hotel service response body", "error", err)
		}
	}()
	if resp.StatusCode == http.StatusNotFound {
		return app.RoomDetails{}, app.ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return app.RoomDetails{}, fmt.Errorf("hotel service returned %d", resp.StatusCode)
	}
	var room app.RoomDetails
	return room, json.NewDecoder(resp.Body).Decode(&room)
}

type existsRequest struct {
	IDs []uuid.UUID `json:"ids"`
}

type existsResponse struct {
	Missing []uuid.UUID `json:"missing"`
}

// MissingGuests calls POST /api/guests/exists and returns the subset of IDs
// that do not exist. The endpoint is read-only so retries are safe.
func (c *HTTPGuestClient) MissingGuests(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	body, err := json.Marshal(existsRequest{IDs: ids})
	if err != nil {
		return nil, err
	}
	resp, err := doWithRetry(ctx, c.client, http.MethodPost, c.baseURL+"/api/guests/exists", body)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			correlation.Logger(ctx).WarnContext(ctx, "close guest service response body", "error", err)
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("guest service returned %d", resp.StatusCode)
	}
	var result existsResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return result.Missing, nil
}

// doWithRetry issues a request with up to 3 attempts. It retries on network
// errors and HTTP 429, 503, and 5xx responses. Backoff is exponential with
// ±25% jitter; Retry-After header (when present) overrides the computed wait,
// clamped to maxBackoff. Retries are skipped when the context deadline would
// expire before the next attempt could complete.
func doWithRetry(ctx context.Context, client *http.Client, method, url string, body []byte) (*http.Response, error) {
	const maxAttempts = 3
	baseBackoff := 100 * time.Millisecond

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		var reqBody io.Reader
		if body != nil {
			reqBody = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
		if err != nil {
			return nil, err
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err == nil && !shouldRetry(resp.StatusCode) {
			return resp, nil
		}

		var retryAfter time.Duration
		if resp != nil {
			retryAfter = parseRetryAfter(resp.Header.Get("Retry-After"))
			lastErr = fmt.Errorf("%s %s returned %d", method, url, resp.StatusCode)
			if err := drainAndCloseResponseBody(ctx, resp.Body); err != nil {
				correlation.Logger(ctx).WarnContext(ctx, "drain and close downstream response body", "url", url, "error", err)
			}
		} else {
			lastErr = err
		}

		if attempt == maxAttempts {
			break
		}

		correlation.Logger(ctx).WarnContext(ctx, "downstream call failed, retrying", "url", url, "attempt", attempt, "error", lastErr)

		var wait time.Duration
		if retryAfter > 0 {
			wait = min(retryAfter, maxBackoff)
		} else {
			// ±25% jitter: multiply by a value in [0.75, 1.25)
			jitter := time.Duration(float64(baseBackoff) * (0.75 + rand.Float64()*0.5)) //#nosec G404 -- math/rand is intentional; jitter does not require cryptographic randomness
			wait = min(jitter, maxBackoff)
			baseBackoff *= 2
		}

		// Skip the retry if the context deadline won't allow enough time for
		// the wait plus a full attempt (using the client's configured timeout).
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= wait+client.Timeout {
			break
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	return nil, lastErr
}

func shouldRetry(status int) bool {
	return status == http.StatusTooManyRequests ||
		status == http.StatusServiceUnavailable ||
		status >= 500
}

// parseRetryAfter parses a Retry-After header value as seconds or HTTP-date.
func parseRetryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil {
		return time.Duration(secs) * time.Second
	}
	for _, layout := range []string{time.RFC1123, time.RFC850, time.ANSIC} {
		if t, err := time.Parse(layout, v); err == nil {
			d := time.Until(t)
			if d < 0 {
				return 0
			}
			return d
		}
	}
	return 0
}

func drainAndCloseResponseBody(ctx context.Context, body io.ReadCloser) error {
	if _, err := io.Copy(io.Discard, body); err != nil {
		if closeErr := body.Close(); closeErr != nil {
			correlation.Logger(ctx).WarnContext(ctx, "close response body after drain failure", "error", closeErr)
		}
		return err
	}
	return body.Close()
}
