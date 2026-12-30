//go:build darwin || linux

// Purpose: Read Unix filesystem revisions and reject followed leaf links.
// Pattern: Build-selected platform adapter.
// Usage: File readers preserve non-blocking opens and directory requirements.
// Related: internal/filemeta/info.go.
package filemeta

import (
	"errors"
	"os"
	"syscall"
)

func Identity(info os.FileInfo) (uint64, uint64, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false
	}
	return uint64(stat.Dev), stat.Ino, true
}
func ChangedAt(info os.FileInfo) int64 {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}
	return changedAt(stat)
}

func OpenLeaf(root *os.Root, name string, flags int, mode os.FileMode) (*os.File, error) {
	flags |= syscall.O_NOFOLLOW | syscall.O_NONBLOCK
	if root == nil {
		return os.OpenFile(name, flags, mode)
	}
	return root.OpenFile(name, flags, mode)
}
func OpenDirectory(root *os.Root, name string) (*os.File, error) {
	return OpenLeaf(root, name, os.O_RDONLY|syscall.O_DIRECTORY, 0)
}

const Nonblock = syscall.O_NONBLOCK

func SyncDir(file *os.File) error { return file.Sync() }
func Executable(info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}

func Lock(f *os.File, exclusive, wait bool) error {
	flags := syscall.LOCK_SH
	if exclusive {
		flags = syscall.LOCK_EX
	}
	if !wait {
		flags |= syscall.LOCK_NB
	}
	return syscall.Flock(int(f.Fd()), flags)
}
func Private(_ string, info os.FileInfo) bool { return info.Mode().Perm()&0077 == 0 }
func Own(_ string, info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid())
}
func Protect(string, bool) error { return nil }

// Scratch returns a temporary file with no independently accessible name.
func Scratch(prefix string) (*os.File, error) {
	f, err := os.CreateTemp("", prefix+"*")
	if err != nil {
		return nil, err
	}
	if err = os.Remove(f.Name()); err != nil {
		return nil, errors.Join(err, f.Close(), os.Remove(f.Name()))
	}
	return f, nil
}

func ChangeStamp(_ *os.Root, _ string, info os.FileInfo) (int64, error) { return ChangedAt(info), nil }

func HandleChangeStamp(_ *os.File, info os.FileInfo) (int64, error) { return ChangedAt(info), nil }

func Pin(path string) (os.FileInfo, int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, 0, err
	}
	return info, ChangedAt(info), nil
}

func InUse(err error) bool { return errors.Is(err, syscall.EBUSY) }
