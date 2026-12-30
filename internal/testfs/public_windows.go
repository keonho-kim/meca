// Purpose: Expose only a disposable test fixture to other users for permission tests.
// Pattern: Build-selected platform adapter.
// Usage: Tests of private key and token stores.
// Related: internal/filemeta/permissions_windows.go.
package testfs

import (
	"os"

	"github.com/keonho-kim/meca/internal/filemeta"
	"golang.org/x/sys/windows"
)

func Expose(path string, _ bool) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	return permissions(path, "D:P(A;;FA;;;"+user.User.Sid.String()+")(A;;FR;;;WD)")
}

func PrivateFile(path string) error { return filemeta.Protect(path, false) }

// An open handle without delete sharing prevents removal on Windows,
// including on volumes that do not enforce NTFS access control lists.
func BlockRemoval(path string) (func() error, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return file.Close, nil
}

func permissions(path, descriptor string) error {
	sd, err := windows.SecurityDescriptorFromString(descriptor)
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
