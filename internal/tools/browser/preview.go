// Purpose: Preview one project HTML directory on a private, short-lived loopback origin.
// Pattern: Session-owned read-only HTTP handler over a rooted filesystem.
// Usage: Browser open(path) starts the listener lazily under the session gate.
// Related: internal/tools/browser/session.go, internal/tools/browser/request.go.
package browser

import (
	"crypto/rand"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type localPreview struct {
	server             http.Server
	root               *os.Root
	dir, prefix, route string
	done               chan struct{}
}

func previewHTML(name string) bool {
	return visiblePath(name) && strings.HasPrefix(mime.TypeByExtension(path.Ext(name)), "text/html")
}

func visiblePath(name string) bool {
	return fs.ValidPath(name) && !strings.HasPrefix(name, ".") && !strings.Contains(name, "/.") && !strings.ContainsAny(name, "\\\x00\r\n")
}

// Allow only ordinary static web resources. Never serve source trees, directory listings or symlink targets.
func previewFile(root *os.Root, name string) (*os.File, error) {
	if !visiblePath(name) {
		return nil, fs.ErrInvalid
	}
	for part := name; part != "."; part = path.Dir(part) {
		stat, err := root.Lstat(part)
		if err != nil {
			return nil, err
		}
		if stat.Mode()&os.ModeSymlink != 0 || part == name && !stat.Mode().IsRegular() {
			return nil, fs.ErrPermission
		}
	}
	return root.Open(name)
}

func (s *Session) previewURL(project *os.Root, name string) (string, error) {
	file, err := previewFile(project, name)
	if err != nil {
		return "", fault.Errorf(diag.BrowserPreview, err)
	}
	file.Close()
	dir := path.Dir(name)
	if s.preview == nil || s.preview.dir != dir {
		root, err := project.OpenRoot(dir)
		if err != nil {
			return "", fault.Errorf(diag.BrowserPreview, err)
		}
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			root.Close()
			return "", fault.Errorf(diag.BrowserPreview, err)
		}
		s.stopPreview()
		p := &localPreview{root: root, dir: dir, route: "/" + rand.Text() + "/", done: make(chan struct{})}
		p.server.Addr = listener.Addr().String()
		p.prefix = "http://" + p.server.Addr + p.route
		p.server.Handler = p
		p.server.ReadHeaderTimeout = 5 * time.Second
		p.server.IdleTimeout = 30 * time.Second
		s.preview = p
		go func() {
			defer close(p.done)
			_ = p.server.Serve(listener)
		}()
	}
	return s.preview.prefix + url.PathEscape(path.Base(name)), nil
}

// Keep the ephemeral loopback capability out of the model-facing page address.
func (s *Session) visibleURL(address string) string {
	if p := s.preview; p != nil {
		if name, ok := strings.CutPrefix(address, p.prefix); ok {
			return "project:/" + strings.TrimPrefix(p.dir+"/", "./") + name
		}
	}
	return address
}

func (s *Session) stopPreview() {
	if p := s.preview; p != nil {
		s.preview = nil
		_ = p.server.Close()
		<-p.done
		_ = p.root.Close()
	}
}

func (p *localPreview) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, ok := strings.CutPrefix(r.URL.Path, p.route)
	if !ok || r.Host != p.server.Addr || (r.Method != "GET" && r.Method != "HEAD") {
		http.NotFound(w, r)
		return
	}
	typ := mime.TypeByExtension(path.Ext(name))
	kind, _, _ := mime.ParseMediaType(typ)
	switch kind {
	case "text/html", "text/css", "text/javascript", "application/javascript", "application/wasm":
	default:
		if !strings.HasPrefix(kind, "image/") && !strings.HasPrefix(kind, "font/") && !strings.HasPrefix(kind, "video/") && !strings.HasPrefix(kind, "audio/") {
			http.NotFound(w, r)
			return
		}
	}
	file, err := previewFile(p.root, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'self' data:; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'; worker-src 'none'")
	http.ServeContent(w, r, name, info.ModTime(), file)
}
