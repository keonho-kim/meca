// Purpose: Expose only a disposable test fixture to other users for permission tests.
// Pattern: Build-selected platform adapter.
// Usage: Tests of private key and token stores.
// Related: internal/filemeta/permissions_windows.go.
package testfs

import "golang.org/x/sys/windows"

func Expose(path string, _ bool) error {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;WD)")
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
