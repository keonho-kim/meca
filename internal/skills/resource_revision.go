// Purpose: Bind a resource page sequence to its pinned file identity and masking revision.
// Pattern: Filesystem version value.
// Usage: ResourceFile returns Revision and requires it on continuation pages.
// Related: internal/skills/resource_file.go, internal/skills/resources.go.
package skills

import (
	"crypto/sha256"
	"fmt"
	"os"

	"github.com/keonho-kim/meca/internal/filemeta"
)

func resourceRevision(file *os.File, info os.FileInfo, version int) (string, error) {
	changed, err := filemeta.HandleChangeStamp(file, info)
	if err != nil {
		return "", err
	}
	var device, inode uint64
	if dev, ino, ok := filemeta.Identity(info); ok {
		device, inode = dev, ino
	}
	identity := fmt.Sprintf("%d:%d:%d:%d:%d:%d:%d", device, inode, info.Size(), info.ModTime().UnixNano(), changed, info.Mode(), version)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(identity))), nil
}
