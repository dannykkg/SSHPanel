//go:build !darwin

package sshpool

import (
	"context"
	"os"

	"sshpanel/internal/apperr"
)

func resizeLocalPTY(_ *os.File, _, _ int) error {
	return nil
}

func (p *Pool) openLocalTerminal(_ context.Context, _, _, _ string, _, _ int, _ func(string, []byte), _ func(string)) (string, error) {
	return "", apperr.New("sshpool.local_pty_unsupported", "local terminal is not supported on this OS yet")
}
