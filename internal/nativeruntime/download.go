// Purpose: Stream extension downloads to disk with cancellation, size and digest checks.
// Pattern: HTTP acquisition boundary without whole-archive allocation.
// Usage: Installer downloads into its unpublished staging directory.
// Related: internal/tools/browser/runtime/download.go, internal/tools/desktop/install.go.
package nativeruntime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const maxDownload = 256 << 20

func Download(ctx context.Context, client *http.Client, url, digestHex, path string) (err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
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
	defer func() { err = errors.Join(err, file.Close()) }()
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
