package filelock

import (
	"errors"
	"io/fs"
	"os"
	"sync"
	"syscall"
	"time"
)

// inUseWait bounds how long ReadFile and Rename wait for another handle.
const inUseWait = time.Second

// errInUse is Windows' ERROR_SHARING_VIOLATION; syscall names no constant.
const errInUse syscall.Errno = 32

// blocked names the files a wait was in vain for. Many callers sit on a UI
// thread: a file that stays refused (another program holds it, its rights say
// no) costs one wait, not one per call. The next success forgets it.
var blocked sync.Map

// Rename is os.Rename for a state file others read without the lock. Windows
// refuses to replace a file while any handle has it open, for the moment a
// reader (or a virus scanner) takes; that is waited out.
func Rename(from, to string) error {
	return waitInUse("rename "+to, func() error { return os.Rename(from, to) })
}

// ReadFile is os.ReadFile for such a file: Windows refuses to open it while
// Rename replaces it.
func ReadFile(path string) (data []byte, err error) {
	err = waitInUse("read "+path, func() error {
		data, err = os.ReadFile(path)
		return err
	})
	return data, err
}

func waitInUse(key string, do func() error) error {
	end := time.Now().Add(inUseWait)
	for {
		err := do()
		if err == nil || !inUse(err) {
			blocked.Delete(key)
			return err
		}
		if _, vain := blocked.Load(key); vain {
			return err
		}
		if time.Now().After(end) {
			blocked.Store(key, true)
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// inUse: a rename is answered "access denied", an open "sharing violation".
func inUse(err error) bool {
	return retryPermission && (errors.Is(err, fs.ErrPermission) || errors.Is(err, errInUse))
}
