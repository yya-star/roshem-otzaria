//go:build windows

package main

import (
	"errors"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// OPENFILENAMEW (Win32 common dialog). Keep all buffers alive until the dialog closes.
type openFileName struct {
	Size                      uint32
	Owner, Instance           uintptr
	Filter, Custom            *uint16
	MaxCustom, FilterIndex    uint32
	File                      *uint16
	MaxFile                   uint32
	FileTitle                 *uint16
	MaxTitle                  uint32
	InitialDir, Title         *uint16
	Flags                     uint32
	FileOffset, FileExtension uint16
	DefaultExt                *uint16
	Data, Hook                uintptr
	Template                  *uint16
	Reserved                  uintptr
	ReservedCount, FlagsEx    uint32
}

var picker sync.Mutex

func pickDatabase() (string, error) {
	if !picker.TryLock() {
		return "", errors.New("חלון בחירה כבר פתוח")
	}
	defer picker.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dll := windows.NewLazySystemDLL("comdlg32.dll")
	file := make([]uint16, 32768)
	filter := []uint16{'s', 'e', 'f', 'o', 'r', 'i', 'm', '.', 'd', 'b', 0, 's', 'e', 'f', 'o', 'r', 'i', 'm', '.', 'd', 'b', 0, 0}
	d := openFileName{Title: windows.StringToUTF16Ptr("בחירת ספריית אוצריא • seforim.db"), Filter: &filter[0],
		File: &file[0], MaxFile: uint32(len(file)), FilterIndex: 1, Flags: 0x1000 | 0x800 | 0x8 | 0x4 | 0x80000}
	d.Size = uint32(unsafe.Sizeof(d))
	ok, _, _ := dll.NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&d)))
	runtime.KeepAlive(d)
	if ok == 0 {
		code, _, _ := dll.NewProc("CommDlgExtendedError").Call()
		if code != 0 {
			return "", errors.New("חלון הבחירה לא נפתח. הדביקו את הנתיב ידנית.")
		}
		return "", nil
	}
	return windows.UTF16ToString(file), nil
}
