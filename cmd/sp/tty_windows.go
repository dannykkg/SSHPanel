//go:build windows

package main

import (
	"time"

	"golang.org/x/term"
)

// Windows consoles: x/term switches the console to raw mode with virtual
// terminal input/output, so the remote PTY's escape sequences work.
func isTerminal(fd int) bool { return term.IsTerminal(fd) }

func getTermSize(fd int) (cols, rows int) {
	if w, h, err := term.GetSize(fd); err == nil && w > 0 && h > 0 {
		return w, h
	}
	return 100, 24
}

func makeRawTerminal(fd int) (restore func(), err error) {
	st, err := term.MakeRaw(fd)
	if err != nil {
		return func() {}, err
	}
	return func() { _ = term.Restore(fd, st) }, nil
}

// Windows has no SIGWINCH; poll the console size instead.
func watchTermResize(fd int, onResize func(cols, rows int)) func() {
	stop := make(chan struct{})
	go func() {
		lastW, lastH := getTermSize(fd)
		t := time.NewTicker(400 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if w, h := getTermSize(fd); w != lastW || h != lastH {
					lastW, lastH = w, h
					onResize(w, h)
				}
			}
		}
	}()
	return func() { close(stop) }
}
