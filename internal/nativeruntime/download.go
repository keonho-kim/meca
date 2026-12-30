// Purpose: Stream extension downloads to disk with cancellation, size and digest checks.
// Pattern: HTTP acquisition boundary without whole-archive allocation.
// Usage: Installer downloads into its unpublished staging directory.
// Related: internal/tools/browser/runtime/install.go, internal/tools/desktop/bundle/install.go.
package nativeruntime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const maxDownload = 256 << 20

// DownloadClient enforces the shared transport policy. Origins serving
// unpinned browser metadata additionally disallow changes to the exact URL.
func DownloadClient(fixedOrigins ...string) *http.Client {
	return &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Hostname() == "" {
			return fault.Errorf(diag.ExtensionRedirect)
		}
		if len(via) > 0 {
			origin := via[0].URL
			// Asset redirects can contain temporary signed addresses.
			req.Header.Del("Referer")
			if req.URL.Host != origin.Host {
				req.Header.Del("Authorization")
			}
			for _, host := range fixedOrigins {
				if origin.Host == host && req.URL.String() != origin.String() {
					return fault.Errorf(diag.ExtensionRedirect)
				}
			}
		}
		return nil
	}}
}

func Download(ctx context.Context, client *http.Client, url, digestHex, path string) (err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if request.URL.Scheme != "https" || request.URL.Hostname() == "" || request.URL.User != nil {
		return fault.Errorf(diag.ExtensionRedirect)
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, response.Body.Close()) }()
	if response.StatusCode != http.StatusOK {
		return fault.Errorf(diag.ExtensionDownload, response.StatusCode)
	}
	if response.ContentLength > maxDownload {
		return fault.Errorf(diag.ExtensionSize)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, file.Close())
		if err != nil {
			err = errors.Join(err, os.Remove(path))
		}
	}()
	digest := sha256.New()
	var writer io.Writer = file
	if digestHex != "" {
		writer = io.MultiWriter(file, digest)
	}
	n, err := io.Copy(writer, io.LimitReader(response.Body, maxDownload+1))
	if err != nil {
		return err
	}
	if n > maxDownload {
		return fault.Errorf(diag.ExtensionSize)
	}
	if digestHex != "" && hex.EncodeToString(digest.Sum(nil)) != digestHex {
		return fault.Errorf(diag.ExtensionIntegrity)
	}
	return file.Sync()
}
