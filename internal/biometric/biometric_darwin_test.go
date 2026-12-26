//go:build darwin

package biometric

import "testing"

// Exercises the Keychain part only; the Touch ID prompt needs a person.
func TestKeychainStoreExistsRemove(t *testing.T) {
	dir := t.TempDir()
	defer Remove(dir)
	if GetStatus(dir).Enrolled {
		t.Fatal("fresh data dir must not be enrolled")
	}
	if err := storeSecret(dir, []byte("master-pw")); err != nil {
		t.Skipf("keychain not writable in this environment: %v", err)
	}
	if !GetStatus(dir).Enrolled {
		t.Fatal("expected enrolled after store")
	}
	if GetStatus(t.TempDir()).Enrolled {
		t.Fatal("other data dirs must not see the item")
	}
	Remove(dir)
	if GetStatus(dir).Enrolled {
		t.Fatal("expected removed")
	}
}
