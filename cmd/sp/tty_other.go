//go:build !darwin && !linux && !windows

package main

func isTerminal(fd int) bool {
	return false
}

func getTermSize(fd int) (cols, rows int) {
	return 100, 24
}

func makeRawTerminal(fd int) (restore func(), err error) {
	return func() {}, nil
}

func watchTermResize(fd int, onResize func(cols, rows int)) func() {
	return func() {}
}
