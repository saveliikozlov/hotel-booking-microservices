package clickhouse

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type cityRow struct {
	City       string `json:"city"`
	HotelCount int64  `json:"hotelCount"`
}

func TestQueryParsesJSONEachRow(t *testing.T) {
	var gotUser, gotKey, gotDB, gotQuote, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser = r.Header.Get("X-ClickHouse-User")
		gotKey = r.Header.Get("X-ClickHouse-Key")
		gotDB = r.URL.Query().Get("database")
		gotQuote = r.URL.Query().Get("output_format_json_quote_64bit_integers")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = io.WriteString(w, "{\"city\":\"Kyiv\",\"hotelCount\":3}\n{\"city\":\"Lviv\",\"hotelCount\":1}\n")
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "team_04", "default", "secret")
	rows, err := query[cityRow](context.Background(), c, "SELECT city, count() FROM hotels")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != 2 || rows[0].City != "Kyiv" || rows[0].HotelCount != 3 || rows[1].City != "Lviv" || rows[1].HotelCount != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	if gotUser != "default" || gotKey != "secret" {
		t.Fatalf("auth headers = %q / %q", gotUser, gotKey)
	}
	if gotDB != "team_04" {
		t.Fatalf("database param = %q", gotDB)
	}
	if gotQuote != "0" {
		t.Fatalf("quote param = %q", gotQuote)
	}
	if !strings.Contains(gotBody, "FORMAT JSONEachRow") {
		t.Fatalf("body missing format suffix: %q", gotBody)
	}
}

func TestQueryReturnsErrorOnNon200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, "boom")
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "team_04", "default", "secret")
	if err := c.Ping(context.Background()); err == nil {
		t.Fatal("expected error on non-200 response")
	}
}
