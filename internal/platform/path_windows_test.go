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
