// Purpose: Authenticate requests and enforce exact Host, Origin and CORS trust boundaries.
// Pattern: HTTP security adapter.
// Usage: Transport.ServeHTTP calls authorize before dispatch or resource admission.
// Related: internal/serverapi/transport.go, internal/serverapi/socket.go.
package serverapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

func validHost(host string) bool {
	if strings.ContainsAny(host, "* /\\@?#\r\n\t") {
		return false
	}
	u, err := url.Parse("http://" + host)
	if err != nil || u.Host != host || u.Hostname() == "" || u.User != nil {
		return false
	}
	if strings.Contains(u.Hostname(), ":") && net.ParseIP(u.Hostname()) == nil {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		return err == nil && n > 0 && n <= 65535
	}
	return !strings.HasSuffix(host, ":")
}
func validOrigin(origin string) bool {
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && validHost(u.Host) && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" && origin == u.Scheme+"://"+u.Host
}
func (t *Transport) authenticates(token string) bool {
	got := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(got[:], t.token[:]) == 1
}

func imageQueryRoute(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/v1/"), "/")
	return len(parts) == 5 && parts[0] == "sessions" && parts[2] == "images" || len(parts) == 7 && parts[0] == "workspaces" && parts[2] == "sessions" && parts[4] == "images"
}

func requestOrigin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
func sameOrigin(r *http.Request) bool {
	return len(r.Header.Values("Origin")) == 1 && r.Header.Get("Origin") == requestOrigin(r)
}

func (t *Transport) checkNetwork(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !checkUIRequest(w, r) {
		return false
	}
	if !t.hosts[strings.ToLower(r.Host)] {
		http.Error(w, diagcatalog.Text(diagcatalog.ServerapiHostIsNotAllowed), http.StatusForbidden)
		return false
	}
	if r.URL.RawQuery != "" && r.URL.Path != "/v1/host/events" && r.URL.Path != "/v1/events" && r.URL.Path != "/v1/files/events" && !uiQuery(r) && !imageQueryRoute(r) {
		http.Error(w, diagcatalog.Text(diagcatalog.ServerapiQueryParametersAreNotSupported), http.StatusBadRequest)
		return false
	}
	if origin := r.Header.Get("Origin"); len(r.Header.Values("Origin")) > 0 {
		if len(r.Header.Values("Origin")) != 1 || !t.origins[origin] && !sameOrigin(r) {
			http.Error(w, diagcatalog.Text(diagcatalog.ServerapiOriginIsNotAllowed), http.StatusForbidden)
			return false
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Expose-Headers", "Grpc-Status, Grpc-Message, Grpc-Status-Details-Bin")
	}
	if r.Method == http.MethodOptions {
		if r.Header.Get("Origin") == "" {
			http.Error(w, diagcatalog.Text(diagcatalog.ServerapiOriginIsRequired), http.StatusForbidden)
			return false
		}
		method := r.Header.Get("Access-Control-Request-Method")
		if method != "GET" && method != "POST" && method != "DELETE" {
			http.Error(w, diagcatalog.Text(diagcatalog.ServerapiMethodIsNotAllowed), http.StatusForbidden)
			return false
		}
		for _, header := range strings.Split(r.Header.Get("Access-Control-Request-Headers"), ",") {
			switch strings.ToLower(strings.TrimSpace(header)) {
			case "", "authorization", "x-meca-ui", "x-meca-workspace", "content-type", "last-event-id", "connect-protocol-version", "connect-timeout-ms", "x-grpc-web", "grpc-timeout", "x-user-agent":
			default:
				http.Error(w, diagcatalog.Text(diagcatalog.ServerapiHeaderIsNotAllowed), http.StatusForbidden)
				return false
			}
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, X-Meca-UI, X-Meca-Workspace, Content-Type, Last-Event-ID, Connect-Protocol-Version, Connect-Timeout-Ms, X-Grpc-Web, Grpc-Timeout, X-User-Agent")
		w.WriteHeader(http.StatusNoContent)
		return false
	}
	return true
}

// Authorize exactly once. The native socket authenticates its first frame.
// Host controls always require a bearer. The UI event stream requires a cookie.
func (t *Transport) authorize(r *http.Request, host bool) (*http.Request, func(), bool) {
	if t.ui.staticRequest(r) || t.ui.publicSession(r) || t.socketHandshake(r) || !t.ui.cookieStream(r) && t.bearerAuthenticated(r) {
		return r, nil, true
	}
	// A rejected explicit credential must never fall through to an ambient cookie.
	if host || len(r.Header.Values("Authorization")) != 0 {
		return r, nil, false
	}
	return t.browserRequest(r)
}

func (t *Transport) bearerAuthenticated(r *http.Request) bool {
	values := r.Header.Values("Authorization")
	return len(values) == 1 && strings.HasPrefix(values[0], "Bearer ") && t.authenticates(strings.TrimPrefix(values[0], "Bearer "))
}
