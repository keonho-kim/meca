//go:build !server

// Purpose: Bind local UI privileges to a direct loopback connection, never a proxy assertion.
// Pattern: Transport trust boundary before ticket exchange and on every local session use.
// Usage: Native and browser launches share this check. A local address alone grants no access.
// Related: internal/runtime/launch/tickets.go, internal/serverapi/browser_sessions.go.
package serverapi

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
)

// Forwarding headers may only reduce trust. The actual listener and peer
// addresses come from net/http. Never infer a local connection from Host.
func localUI(r *http.Request) bool {
	local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if !ok || !local.IP.IsLoopback() {
		return false
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !peer.Addr().IsLoopback() {
		return false
	}
	if len(r.Header.Values("Origin")) > 0 && !sameOrigin(r) {
		return false
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return false
	}
	const forwarded = "X-Forwarded-"
	for k := range r.Header {
		if strings.EqualFold(k, "Forwarded") || strings.EqualFold(k, "Via") || strings.EqualFold(k, "X-Real-Ip") ||
			len(k) >= len(forwarded) && strings.EqualFold(k[:len(forwarded)], forwarded) {
			return false
		}
	}
	authority := r.Host
	if !strings.Contains(authority, ":") {
		port := "80"
		if r.TLS != nil {
			port = "443"
		}
		authority = net.JoinHostPort(authority, port)
	}
	host, port, err := net.SplitHostPort(authority)
	if err != nil || port != strconv.Itoa(local.Port) {
		return false
	}
	return strings.EqualFold(host, "localhost") || local.IP.Equal(net.ParseIP(host))
}
