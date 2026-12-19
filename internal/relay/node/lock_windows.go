//go:build windows

package node

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

var ErrAlreadyRunning = errors.New("another node agent instance is already running")

const winLockOffset = 0x7FFF0000

type LockHolder struct {
	PID   int    `json:"pid"`
	Owner string `json:"owner"` // "desktop" | "cli"
}

type InstanceLock struct {
	file *os.File
	path string
}

func LockPathForConfig(cfgPath string) string {
	if cfgPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(cfgPath), "node_agent.lock")
}

func readHolderFromFile(path string) LockHolder {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return LockHolder{}
	}
	var h LockHolder
	_ = json.Unmarshal(raw, &h)
	return h
}

func AcquireInstanceLock(lockPath, owner string) (*InstanceLock, LockHolder, error) {
	if lockPath == "" {
		return nil, LockHolder{}, nil
	}
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		return nil, LockHolder{}, err
	}
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, LockHolder{}, err
	}
	ol := &windows.Overlapped{Offset: winLockOffset}
	err = windows.LockFileEx(
		windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0, ol,
	)
	if err != nil {
		_ = f.Close()
		return nil, readHolderFromFile(lockPath), ErrAlreadyRunning
	}
	holder := LockHolder{PID: os.Getpid(), Owner: owner}
	data, _ := json.Marshal(holder)
	_ = f.Truncate(0)
	_, _ = f.Seek(0, 0)
	_, _ = f.Write(data)
	_ = f.Sync()
	return &InstanceLock{file: f, path: lockPath}, holder, nil
}

func ProbeInstanceLock(lockPath string) (held bool, holder LockHolder) {
	if lockPath == "" {
		return false, LockHolder{}
	}
	f, err := os.OpenFile(lockPath, os.O_RDWR, 0o600)
	if err != nil {
		return false, LockHolder{}
	}
	defer f.Close()
	ol := &windows.Overlapped{Offset: winLockOffset}
	err = windows.LockFileEx(
		windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0, ol,
	)
	if err != nil {
		return true, readHolderFromFile(lockPath)
	}
	_ = windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, ol)
	return false, LockHolder{}
}

func (l *InstanceLock) Release() {
	if l == nil || l.file == nil {
		return
	}
	ol := &windows.Overlapped{Offset: winLockOffset}
	_ = windows.UnlockFileEx(windows.Handle(l.file.Fd()), 0, 1, 0, ol)
	_ = l.file.Close()
	l.file = nil
}
