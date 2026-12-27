package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procReplaceFile = syscall.NewLazyDLL("kernel32.dll").NewProc("ReplaceFileW")

// hasSeveralNames returns true if the file has hard links.
func hasSeveralNames(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()

	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info); err != nil {
		return false, err
	}
	return info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 && info.NumberOfLinks > 1, nil
}

func isReadOnly(err error) bool {
	return errors.Is(err, windows.ERROR_WRITE_PROTECT)
}

// canWriteInstead returns true if a file can't be replaced because of what it
// is or who has it open, and not because of a problem with the disk.
func canWriteInstead(err error) bool {
	for _, e := range []error{
		windows.ERROR_ACCESS_DENIED, windows.ERROR_SHARING_VIOLATION, windows.ERROR_NOT_SUPPORTED,
		windows.ERROR_INVALID_FUNCTION, windows.ERROR_UNABLE_TO_REMOVE_REPLACED,
	} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// copyAccess gives f the permissions of the file at path, if there is one.
func copyAccess(path string, f *os.File) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		// everyone can read the file, or the filesystem has no permissions
		return nil
	}

	// protected, or the ones of the directory would be added
	return windows.SetNamedSecurityInfo(f.Name(), windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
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
	// for attributes and streams. Not being able to keep the permissions is an
	// error.
	const ignoreMergeErrors = 0x2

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
		ignoreMergeErrors, 0, 0)
	if ok == 0 {
		return err
	}
	return nil
}
