//go:build !windows

package node

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

var ErrAlreadyRunning = errors.New("another node agent instance is already running")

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
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, readHolderFromFile(lockPath), ErrAlreadyRunning
		}
		return nil, LockHolder{}, err
	}
	holder := LockHolder{PID: os.Getpid(), Owner: owner}
	data, _ := json.Marshal(holder)
	_ = f.Truncate(0)
	_, _ = f.Seek(0, 0)
	_, _ = f.Write(data)
	_ = f.Sync()
	return &InstanceLock{file: f, path: lockPath}, holder, nil
}

// ProbeInstanceLock checks whether another process currently holds lockPath without keeping the lock.
func ProbeInstanceLock(lockPath string) (held bool, holder LockHolder) {
	if lockPath == "" {
		return false, LockHolder{}
	}
	f, err := os.OpenFile(lockPath, os.O_RDWR, 0o600)
	if err != nil {
		return false, LockHolder{}
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return true, readHolderFromFile(lockPath)
		}
		return false, LockHolder{}
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false, LockHolder{}
}

func (l *InstanceLock) Release() {
	if l == nil || l.file == nil {
		return
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
	l.file = nil
}
