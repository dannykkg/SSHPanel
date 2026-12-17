//go:build !darwin

package sshpool

import (
	"context"
	"errors"
	"os"
)

func resizeLocalPTY(_ *os.File, _, _ int) error {
	return nil
}

func (p *Pool) openLocalTerminal(_ context.Context, _, _, _ string, _, _ int, _ func(string, []byte), _ func(string)) (string, error) {
	return "", errors.New("当前系统暂不支持本机 PTY 终端")
}
