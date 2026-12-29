// Purpose: Measure Windows working sets and available physical memory.
// Pattern: Build-selected platform adapter.
// Usage: Parent statistics and browser telemetry sample only descendants of an owned process.
// Related: internal/processmemory/resident.go.
package processmemory

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procMemory   = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	globalMemory = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
)

func Pressure() (bool, error) {
	var m struct {
		Size, Load       uint32
		Total, Available uint64
		Rest             [5]uint64
	}
	m.Size = uint32(unsafe.Sizeof(m))
	if ok, _, e := globalMemory.Call(uintptr(unsafe.Pointer(&m))); ok == 0 {
		return false, e
	}
	return m.Available < 512<<20, nil
}

func residentBytes(pid int) (uint64, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(h)
	var m struct {
		Size, Faults     uint32
		Peak, WorkingSet uintptr
		Rest             [6]uintptr
	}
	m.Size = uint32(unsafe.Sizeof(m))
	if ok, _, e := procMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.Size)); ok == 0 {
		return 0, e
	}
	return uint64(m.WorkingSet), nil
}

func searchBytes(shell int, match func(string) bool) uint64 {
	size, _ := TreeBytes(shell, match)
	return size
}

func TreeBytes(root int, match func(string) bool) (total uint64, count int) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snap)
	type child struct {
		pid      uint32
		included bool
	}
	children := make(map[uint32][]child)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for e := windows.Process32First(snap, &entry); e == nil; e = windows.Process32Next(snap, &entry) {
		if entry.ProcessID == 0 || entry.ProcessID == uint32(root) {
			continue
		}
		parent := entry.ParentProcessID
		children[parent] = append(children[parent], child{entry.ProcessID, match == nil || match(windows.UTF16ToString(entry.ExeFile[:]))})
	}
	tree := []child{{uint32(root), match == nil}}
	for i := 0; i < len(tree); i++ {
		node := tree[i]
		if node.included {
			if rss, err := residentBytes(int(node.pid)); err == nil {
				total += rss
				count++
			}
		}
		tree = append(tree, children[node.pid]...)
	}
	return
}
