package node

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInstanceLockMutualExclusion(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "node_agent.lock")

	lk, holder, err := AcquireInstanceLock(lockPath, "cli")
	if err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}
	if holder.PID != os.Getpid() || holder.Owner != "cli" {
		t.Fatalf("unexpected holder: %+v", holder)
	}

	// Second acquire must fail cleanly with ErrAlreadyRunning and report holder info
	lk2, holder2, err2 := AcquireInstanceLock(lockPath, "desktop")
	if !errors.Is(err2, ErrAlreadyRunning) {
		if lk2 != nil {
			lk2.Release()
		}
		t.Fatalf("expected ErrAlreadyRunning, got err=%v", err2)
	}
	if holder2.PID != os.Getpid() || holder2.Owner != "cli" {
		t.Fatalf("unexpected second holder info: %+v", holder2)
	}

	held, probed := ProbeInstanceLock(lockPath)
	if !held || probed.Owner != "cli" || probed.PID != os.Getpid() {
		t.Fatalf("expected ProbeInstanceLock held=true owner=cli, got held=%v holder=%+v", held, probed)
	}

	lk.Release()

	heldAfter, _ := ProbeInstanceLock(lockPath)
	if heldAfter {
		t.Fatalf("expected lock to be released")
	}

	lk3, _, err3 := AcquireInstanceLock(lockPath, "desktop")
	if err3 != nil {
		t.Fatalf("re-acquire after release failed: %v", err3)
	}
	lk3.Release()
}
