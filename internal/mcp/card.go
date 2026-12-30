// Purpose: Read public discovery metadata independently of authenticated MCP sessions.
// Pattern: Same-endpoint discovery adapter.
// Usage: The settings inspector requests a card without starting a session.
// Related: internal/mcp/runtime.go.
package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

func card(ctx context.Context, e entry) (any, error) {
	if e.Transport != "http" {
		return nil, invalid("HTTP server required")
	}
	ctx, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	return publicMetadata(ctx, strings.TrimSuffix(e.Target, "/")+"/server-card", "application/mcp-server-card+json", "card", 256<<10)
}

// Public discovery does not borrow SDK credentials, follow redirects or
// decode a truncated response as a complete catalog.
func publicMetadata(ctx context.Context, address, accept, operation string, limit int64) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || req.URL.User != nil {
		return nil, failed(ctx, operation)
	}
	req.Header.Set("Accept", accept)
	t := newHTTPTransport()
	defer t.CloseIdleConnections()
	resp, err := t.RoundTrip(req)
	if err != nil {
		return nil, failed(ctx, operation)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > limit {
		return nil, failed(ctx, operation)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(data)) > limit || !json.Valid(data) {
		return nil, failed(ctx, operation)
	}
	return data, nil
}
