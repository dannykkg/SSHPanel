package agentvault

import (
	"encoding/binary"
	"fmt"
	"io"
)

const (
	FrameStdin    byte = 1
	FrameStdinEOF byte = 2
	FrameStdout   byte = 3
	FrameStderr   byte = 4
	FrameResize   byte = 5
	FrameExit     byte = 6

	maxFrameSize = 4 * 1024 * 1024 // 4 MB safety guard
)

// WriteFrame writes a length-prefixed binary stream frame: [1B type][4B big-endian len][payload].
func WriteFrame(w io.Writer, typ byte, payload []byte) error {
	var hdr [5]byte
	hdr[0] = typ
	binary.BigEndian.PutUint32(hdr[1:], uint32(len(payload)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(payload) > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

// ReadFrame reads a single length-prefixed binary stream frame.
func ReadFrame(r io.Reader) (byte, []byte, error) {
	var hdr [5]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	typ := hdr[0]
	n := binary.BigEndian.Uint32(hdr[1:])
	if n > maxFrameSize {
		return 0, nil, fmt.Errorf("frame too large: %d", n)
	}
	if n == 0 {
		return typ, nil, nil
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return 0, nil, err
	}
	return typ, buf, nil
}

func EncodeResize(cols, rows int) []byte {
	var b [4]byte
	if cols < 0 {
		cols = 0
	}
	if rows < 0 {
		rows = 0
	}
	binary.BigEndian.PutUint16(b[0:2], uint16(cols))
	binary.BigEndian.PutUint16(b[2:4], uint16(rows))
	return b[:]
}

func DecodeResize(b []byte) (cols, rows int) {
	if len(b) < 4 {
		return 80, 24
	}
	return int(binary.BigEndian.Uint16(b[0:2])), int(binary.BigEndian.Uint16(b[2:4]))
}

func EncodeExit(code int) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(int32(code)))
	return b[:]
}

func DecodeExit(b []byte) int {
	if len(b) < 4 {
		return 1
	}
	return int(int32(binary.BigEndian.Uint32(b[:])))
}
