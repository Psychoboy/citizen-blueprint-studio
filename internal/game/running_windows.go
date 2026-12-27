package game

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Running reports whether the game is open.
func Running() bool {
	list, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(list)
	p := windows.ProcessEntry32{}
	p.Size = uint32(unsafe.Sizeof(p))
	for err = windows.Process32First(list, &p); err == nil; err = windows.Process32Next(list, &p) {
		if strings.EqualFold(windows.UTF16ToString(p.ExeFile[:]), "StarCitizen.exe") {
			return true
		}
	}
	return false
}
