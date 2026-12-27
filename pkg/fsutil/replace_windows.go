package fsutil

import (
	"errors"
	"fmt"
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

// createLike creates a file with the permissions of the file original, if there
// is one. It has them from the start, so that nobody else can open it before.
func createLike(original, path string, _ fs.FileMode) (*os.File, error) {
	attributes, err := accessOf(original)
	if err != nil {
		return nil, fmt.Errorf("reading the permissions of the file: %w", err)
	}

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}

	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, attributes,
		windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "create", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// accessOf returns the permissions of a file, for a new one. It returns nil for
// the ones of the directory.
func accessOf(path string) (*windows.SecurityAttributes, error) {
	old, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, windows.ERROR_INVALID_FUNCTION) || errors.Is(err, windows.ERROR_NOT_SUPPORTED) {
		// a new file, or a filesystem without permissions, such as the one of WSL
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	acl, _, err := old.DACL()
	if err != nil || acl == nil {
		// everyone can read the file, or the filesystem has no permissions
		return nil, nil
	}

	sd, err := windows.NewSecurityDescriptor()
	if err != nil {
		return nil, err
	}
	if err := sd.SetDACL(acl, true, false); err != nil {
		return nil, err
	}
	// protected, or the ones of the directory would be added
	if err := sd.SetControl(windows.SE_DACL_PROTECTED, windows.SE_DACL_PROTECTED); err != nil {
		return nil, err
	}

	ret := &windows.SecurityAttributes{SecurityDescriptor: sd}
	ret.Length = uint32(unsafe.Sizeof(*ret))
	return ret, nil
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
