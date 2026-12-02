package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ewurch/bragger/internal/models"
)

func TestModifyBreaksStaleLock(t *testing.T) {
	store, path := setupKBTestStorage(t)
	lockPath := path + ".lock"
	if err := os.WriteFile(lockPath, nil, 0644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-11 * time.Second)
	if err := os.Chtimes(lockPath, old, old); err != nil {
		t.Fatal(err)
	}

	if err := store.Add(models.NewContextEntry("achievement", "Shipped", "user")); err != nil {
		t.Fatalf("Add with a stale lock: %v", err)
	}
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Errorf("lock file left behind: %v", err)
	}
}

func TestModifyTimesOutOnFreshLock(t *testing.T) {
	defer func(d time.Duration) { lockTimeout = d }(lockTimeout)
	lockTimeout = 200 * time.Millisecond

	store, path := setupKBTestStorage(t)
	lockPath := path + ".lock"
	if err := os.WriteFile(lockPath, nil, 0644); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	err := store.Add(models.NewContextEntry("achievement", "Shipped", "user"))
	if waited := time.Since(start); waited < lockTimeout {
		t.Errorf("gave up after %v, want at least %v", waited, lockTimeout)
	}
	want := "another bragger command is using " + path + "; if none is running, delete " + lockPath
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("saved without the lock")
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Errorf("removed the other command's lock: %v", err)
	}
}

func TestModifyReleasesLockOnError(t *testing.T) {
	store, path := setupKBTestStorage(t)
	if err := store.Remove("kb-none"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Remove = %v, want not found", err)
	}
	if _, err := os.Stat(path + ".lock"); !os.IsNotExist(err) {
		t.Errorf("lock file left behind: %v", err)
	}
}

func TestModifyTimesOutOnStaleLockItCannotRemove(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	defer func(d time.Duration) { lockTimeout = d }(lockTimeout)
	lockTimeout = 200 * time.Millisecond

	store, path := setupKBTestStorage(t)
	dir, lockPath := filepath.Dir(path), path+".lock"
	if err := os.WriteFile(lockPath, nil, 0644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-11 * time.Second)
	if err := os.Chtimes(lockPath, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0755) })
	if f, err := os.Create(filepath.Join(dir, "probe")); err == nil {
		f.Close()
		t.Skip("this OS ignores read-only directories")
	}

	err := store.Add(models.NewContextEntry("achievement", "Shipped", "user"))
	want := "another bragger command is using " + path + "; if none is running, delete " + lockPath
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}
