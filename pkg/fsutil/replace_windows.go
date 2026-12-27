package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
	"time"
	"unsafe"
)

var procReplaceFile = syscall.NewLazyDLL("kernel32.dll").NewProc("ReplaceFileW")

// copyOwner does nothing, because ReplaceFileW keeps the permissions.
func copyOwner(path string, f *os.File) error {
	return nil
}

func replaceFile(from, to string) error {
	const (
		attempts = 10
		wait     = 20 * time.Millisecond
	)

	var err error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			time.Sleep(wait)
		}

		if _, statErr := os.Stat(to); errors.Is(statErr, fs.ErrNotExist) {
			err = os.Rename(from, to)
		} else {
			err = replaceFileW(from, to)
		}
		if err == nil {
			return nil
		}
		// something else can have the file open for a moment, such as a virus
		// scanner
	}

	return err
}

func replaceFileW(from, to string) error {
	const (
		ignoreMergeErrors = 0x2
		ignoreACLErrors   = 0x4
	)

	fromPtr, err := syscall.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	toPtr, err := syscall.UTF16PtrFromString(to)
	if err != nil {
		return err
	}

	ok, _, err := procReplaceFile.Call(
		uintptr(unsafe.Pointer(toPtr)), uintptr(unsafe.Pointer(fromPtr)), 0, //nolint:gosec
		ignoreMergeErrors|ignoreACLErrors, 0, 0)
	if ok == 0 {
		return err
	}
	return nil
}
