// Purpose: Stream fixed runtime downloads to disk with cancellation, size and digest checks.
// Pattern: HTTP acquisition boundary without whole-archive allocation.
// Usage: Installer downloads into its unpublished staging directory.
// Related: internal/tools/browser/runtime/install.go, internal/tools/browser/runtime/assets.go.
package runtime

import (
	"context"
	"net/http"
	"strings"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/nativeruntime"
)

var downloadClient = &http.Client{Timeout: 10 * time.Minute, CheckRedirect: runtimeRedirect}

func runtimeRedirect(req *http.Request, via []*http.Request) error {
	invalid := len(via) > 10 || req.URL.Scheme != "https" || req.URL.User != nil
	if len(via) > 0 {
		switch via[0].URL.Host {
		case "storage.googleapis.com":
			invalid = invalid || req.URL.String() != via[0].URL.String()
		case "googlechromelabs.github.io":
			invalid = invalid || req.URL.String() != via[0].URL.String()
		}
	}
	if invalid {
		return fault.Errorf(diag.BrowserInput, diag.Text(diag.BrowserInvalidRedirect))
	}
	return nil
}

func download(ctx context.Context, client *http.Client, value asset, path string) (err error) {
	if value.zip && !strings.HasPrefix(value.url, "https://storage.googleapis.com/chrome-for-testing-public/") {
		return fault.Errorf(diag.BrowserStableMetadata)
	}
	return nativeruntime.Download(ctx, client, value.url, value.digest, path)
}
