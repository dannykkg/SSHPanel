// Package biometric stores the vault master password behind the OS biometric
// prompt (Touch ID on macOS) so the vault can be unlocked without typing it.
// It is optional: the master password always keeps working.
package biometric

import (
	"crypto/sha256"
	"encoding/hex"

	"sshpanel/internal/apperr"
)

// Status describes biometric unlock support on this machine.
type Status struct {
	Supported bool   `json:"supported"` // built for a platform with an implementation
	Available bool   `json:"available"` // a sensor is present and enrolled
	Kind      string `json:"kind"`      // "touchid" | ""
	Enrolled  bool   `json:"enrolled"`  // a master password is stored for this data dir
	Reason    string `json:"reason,omitempty"`
}

var ErrUnsupported = apperr.New("biometric.unsupported", "biometric unlock is not available on this device")
var ErrCanceled = apperr.New("biometric.canceled", "biometric check was canceled or failed")
var ErrNotEnrolled = apperr.New("biometric.not_enrolled", "biometric unlock is not set up")

const service = "SSHPanel Vault"

// account ties the Keychain item to one data directory, so test or portable data
// dirs never read each other's password.
func account(dataDir string) string {
	sum := sha256.Sum256([]byte(dataDir))
	return "vault-" + hex.EncodeToString(sum[:8])
}
