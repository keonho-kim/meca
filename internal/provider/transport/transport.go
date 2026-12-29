// Purpose: Send one authenticated HTTP attempt with idle detection and explicit status errors.
// Pattern: HTTP Adapter.
// Usage: Generation and metadata exchange owners call SendOnce within their retry loops.
// Related: internal/provider/discovery/client.go, internal/provider/transport/idle.go, internal/provider/transport/errors.go.
package transport

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/runtime/watchdog"
)

func (c *Client) NewRequest(ctx context.Context, method, endpoint string, body io.Reader) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	if source, ok := body.(interface {
		Len() int
		Replay() io.Reader
	}); ok {
		request.ContentLength = int64(source.Len())
		request.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(source.Replay()), nil }
	}
	request.Header.Set("Content-Type", "application/json")
	if c.provider == connection.Claude {
		request.Header.Set("anthropic-version", "2026-10-21")
	}
	if c.key != "" {
		ip := net.ParseIP(request.URL.Hostname())
		if request.URL.Scheme != "https" && request.URL.Hostname() != "localhost" && !ip.IsLoopback() {
			return nil, faults.Errorf(diagcatalog.TransportAPIKeysRequireHTTPSOutsideLoopback)
		}
		switch c.provider {
		case connection.Claude:
			request.Header.Set("x-api-key", c.key)
		case connection.Gemini:
			request.Header.Set("x-goog-api-key", c.key)
		default:
			request.Header.Set("Authorization", "Bearer "+c.key)
		}
	}
	return request, nil
}

func (c *Client) SendOnce(request *http.Request, idle time.Duration) (*http.Response, error) {
	if err := c.waitForProvider(request); err != nil {
		if request.Body != nil {
			_ = request.Body.Close()
		}
		return nil, err
	}
	watch := watchdog.New(request.Context(), idle, func() error {
		return faults.New(diagcatalog.DeadlineExceeded, diagcatalog.TransportProviderSentNoResponseDataFor, idle)
	})
	response, err := c.HTTP.Do(request.Clone(watch.Context()))
	watch.Pause()
	if err != nil {
		cause := context.Cause(watch.Context())
		watch.Close()
		if cause != nil {
			return nil, cause
		}
		return nil, faults.Errorf(diagcatalog.TransportProviderConnectionFailed, err)
	}
	response.Body = &idleBody{ReadCloser: response.Body, watch: watch}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		const limit = 16 << 20
		stream := &metadataStream{body: io.LimitedReader{R: response.Body, N: limit + 1}}
		after := response.Header.Get("Retry-After")
		err := decodeProviderError(response.StatusCode, stream, after)
		_, _ = io.Copy(io.Discard, stream)
		readErr := stream.readErr
		if stream.body.N <= 0 {
			readErr = errors.Join(readErr, faults.Errorf(diagcatalog.TransportProviderErrorBodyExceedsMiB))
			err = ParseError(response.StatusCode, nil, after)
		}
		if response.StatusCode == 429 || response.StatusCode == 503 {
			c.throttle(request, err)
		}
		return nil, errors.Join(err, readErr, response.Body.Close())
	}
	return response, nil
}
