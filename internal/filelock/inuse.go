package filelock

import (
	"errors"
	"io/fs"
	"os"
	"runtime"
	"syscall"
	"time"
)

// inUseWait bounds how long ReadFile and Rename wait for another handle.
const inUseWait = time.Second

// errInUse is Windows' ERROR_SHARING_VIOLATION; syscall names no constant.
const errInUse syscall.Errno = 32

// Rename is os.Rename for a state file others read without the lock. Windows
// refuses to replace a file while any handle has it open, for the moment a
// reader (or a virus scanner) takes; that is waited out.
func Rename(from, to string) error {
	return waitInUse(func() error { return os.Rename(from, to) })
}

// ReadFile is os.ReadFile for such a file: Windows refuses to open it while
// Rename replaces it.
func ReadFile(path string) (data []byte, err error) {
	err = waitInUse(func() error {
		data, err = os.ReadFile(path)
		return err
	})
	return data, err
}

func waitInUse(do func() error) error {
	for end := time.Now().Add(inUseWait); ; time.Sleep(5 * time.Millisecond) {
		if err := do(); err == nil || !inUse(err) || time.Now().After(end) {
			return err
		}
	}
}

// inUse: a rename is answered "access denied", an open "sharing violation".
func inUse(err error) bool {
	return runtime.GOOS == "windows" && (errors.Is(err, fs.ErrPermission) || errors.Is(err, errInUse))
}
