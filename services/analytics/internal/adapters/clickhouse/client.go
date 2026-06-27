package clickhouse

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	http     *http.Client
	endpoint string
	database string
	user     string
	password string
}

func NewClient(endpoint, database, user, password string) *Client {
	return &Client{
		http:     &http.Client{Timeout: 15 * time.Second},
		endpoint: strings.TrimRight(endpoint, "/"),
		database: database,
		user:     user,
		password: password,
	}
}

func (c *Client) execute(ctx context.Context, sql string) ([]byte, error) {
	params := url.Values{
		"database": {c.database},
		"output_format_json_quote_64bit_integers": {"0"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+"/?"+params.Encode(), strings.NewReader(sql))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("X-ClickHouse-User", c.user)
	req.Header.Set("X-ClickHouse-Key", c.password)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("clickhouse status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func (c *Client) Ping(ctx context.Context) error {
	_, err := c.execute(ctx, "SELECT 1")
	return err
}

func query[T any](ctx context.Context, c *Client, sql string) ([]T, error) {
	body, err := c.execute(ctx, sql+"\nFORMAT JSONEachRow")
	if err != nil {
		return nil, err
	}

	rows := make([]T, 0)
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var row T
		if err := json.Unmarshal(line, &row); err != nil {
			return nil, fmt.Errorf("decode clickhouse row: %w", err)
		}
		rows = append(rows, row)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}
