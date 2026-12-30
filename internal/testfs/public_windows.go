// Purpose: Expose only a disposable test fixture to other users for permission tests.
// Pattern: Build-selected platform adapter.
// Usage: Tests of private key and token stores.
// Related: internal/filemeta/permissions_windows.go.
package testfs

import (
	"path/filepath"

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

// Windows permits deletion through either the file or its parent. Control
// both for this disposable fixture while retaining owner access to its ACL.
func SetRemovable(path string, enabled bool) error {
	dir := filepath.Dir(path)
	if enabled {
		if err := filemeta.Protect(dir, true); err != nil {
			return err
		}
		return PrivateFile(path)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	// Explicitly deny DELETE and FILE_DELETE_CHILD even when the CI
	// account has additional rights through its group memberships.
	sddl := "D:P(D;;0x00010040;;;WD)(A;;FA;;;" + user.User.Sid.String() + ")"
	if err := permissions(dir, sddl); err != nil {
		return err
	}
	return permissions(path, sddl)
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
