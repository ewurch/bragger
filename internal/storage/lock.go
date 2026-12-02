package storage

import (
	"fmt"
	"os"
	"time"
)

// Lock timing; variables so tests can shorten them.
var (
	lockRetry    = 25 * time.Millisecond
	lockTimeout  = 5 * time.Second
	lockStaleAge = 10 * time.Second
)

// lock creates path.lock, waiting while another bragger command holds it.
// A lock older than lockStaleAge was left by a command that crashed, so it is
// removed; one that cannot be removed waits out the timeout like any other.
// The returned func releases the lock.
func lock(path string) (func(), error) {
	name := path + ".lock"
	deadline := time.Now().Add(lockTimeout)
	for {
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err == nil {
			f.Close()
			return func() { os.Remove(name) }, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}
		if info, err := os.Stat(name); err == nil && time.Since(info.ModTime()) > lockStaleAge && os.Remove(name) == nil {
			continue
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("another bragger command is using %s; if none is running, delete %s", path, name)
		}
		time.Sleep(lockRetry)
	}
}
