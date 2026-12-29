// Purpose: Check drive paths, aliases and portable URI identity.
// Pattern: Build-selected platform adapter.
// Usage: Exercise lexical boundaries without accessing a network drive.
// Related: internal/platform/path.go.
package platform

import "testing"

func TestWindowsPaths(t *testing.T) {
	if !ValidPath("C:/Crème brûlée/한 글.go") || !ValidPath("../test") || !Contains("C:\\Work", "c:/work/file") || Contains("C:\\work", "C:\\worker") || Contains("C:\\", "D:\\other") {
		t.Fatal("drive containment")
	}
	for _, name := range []string{"C:relative", "file:ads", "\\\\host\\share\\doc", "\\\\?\\C:\\temp", "dir/NUL", "D:/AUX.txt", "x. ", "\\relative"} {
		if ValidPath(name) {
			t.Errorf("accepted %q", name)
		}
	}
	if got := FileURL("D:\\A B\\f#1").String(); got != "file:///D:/A%20B/f%231" {
		t.Fatal(got)
	}
}

func TestWindowsExplicitShare(t *testing.T) {
	base := "\\\\server\\share\\design"
	if !ValidWorkspacePath(base) || !ValidTarget(base, "//SERVER/share/design/file.go") || ValidPath(base) {
		t.Fatal("selected share boundary")
	}
	for _, path := range []string{"\\\\other\\data\\x", "//server/share/design/../elsewhere", "//server/share/design2/key"} {
		if ValidTarget(base, path) || ValidTarget("D:\\work", path) {
			t.Fatal(path)
		}
	}
	for _, path := range []string{"\\\\server", "\\\\.\\pipe\\input", "//?/UNC/s/share", "//server/IPC$/test", "//server/share/a:stream", "//server/pipe/service"} {
		if ValidWorkspacePath(path) {
			t.Fatal(path)
		}
	}
	if got := FileURL(base).String(); got != "file://server/share/design" {
		t.Fatal(got)
	}
}
