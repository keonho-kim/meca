//go:build darwin || windows

// Purpose: Verify HTTPS against local system trust without OS-initiated downloads.
// Pattern: Build-selected platform adapter.
// Usage: Use the pinned dialer and verify both DNS and IP authorities.
// Related: internal/tools/browser/webfetch/client.go.
package webfetch

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func configureOfflineTLS(transport *http.Transport) {
	dial := transport.DialContext
	timeout := transport.TLSHandshakeTimeout
	transport.DialTLSContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		raw, err := dial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		connection := tls.Client(raw, &tls.Config{
			ServerName: host,
			MinVersion: tls.VersionTLS12,
			// The default system verifier can perform network lookups.
			// The callback below checks both the host and the local trust chain.
			InsecureSkipVerify: true,
			VerifyConnection: func(state tls.ConnectionState) error {
				return verifySystemTrust(host, state.PeerCertificates)
			},
		})
		handshake, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		if err := connection.HandshakeContext(handshake); err != nil {
			return nil, errors.Join(err, raw.Close())
		}
		return connection, nil
	}
}

func verifySystemTrust(host string, certificates []*x509.Certificate) error {
	if len(certificates) == 0 {
		return fault.New(diag.PermissionDenied, diag.WebFetchTLSUntrusted)
	}
	// The dial authority includes IP literals, which TLS omits from SNI.
	if err := certificates[0].VerifyHostname(host); err != nil {
		return err
	}
	return offlineChain(host, certificates)
}
