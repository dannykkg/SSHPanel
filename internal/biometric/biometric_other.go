//go:build !darwin

package biometric

// Windows Hello is not implemented yet; the UI hides the option.
func GetStatus(string) Status             { return Status{Reason: "unsupported_platform"} }
func Enroll(string, []byte) error         { return ErrUnsupported }
func Load(string, string) ([]byte, error) { return nil, ErrUnsupported }
func Remove(string)                       {}
