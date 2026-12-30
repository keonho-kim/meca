// Purpose: Protect private Windows state with an inheritable owner-only DACL.
// Pattern: Build-selected platform adapter.
// Usage: Check existing files before use and protect state directories before writing children.
// Related: internal/config/statefs/root.go.
package filemeta

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func trusted(sid, user *windows.SID) bool {
	return sid.Equals(user) || sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid)
}

func ownedSecurity(path string, info os.FileInfo, extra windows.SECURITY_INFORMATION) (*windows.SECURITY_DESCRIPTOR, *windows.SID) {
	if Reparse(info) {
		return nil, nil
	}
	token, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, nil
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|extra)
	if err != nil {
		return nil, nil
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || !trusted(owner, token.User.Sid) {
		return nil, nil
	}
	return sd, token.User.Sid
}

func Own(path string, info os.FileInfo) bool {
	sd, _ := ownedSecurity(path, info, 0)
	return sd != nil
}

func Private(path string, info os.FileInfo) bool {
	sd, user := ownedSecurity(path, info, windows.DACL_SECURITY_INFORMATION)
	if sd == nil {
		return false
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		return false
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil {
			return false
		}
		if ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || !trusted((*windows.SID)(unsafe.Pointer(&ace.SidStart)), user) {
			return false
		}
	}
	return true
}

// Apply permissions on a pinned object and never follow a replacement junction.
func Protect(path string, directory bool) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	inherit := ""
	if directory {
		inherit = "OICI"
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;" + inherit + ";FA;;;" + user.User.Sid.String() + ")(A;" + inherit + ";FA;;;SY)(A;" + inherit + ";FA;;;BA)")
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(name, windows.WRITE_DAC|windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(h, &info); err != nil {
		return err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || (info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != directory {
		return os.ErrPermission
	}
	return windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
