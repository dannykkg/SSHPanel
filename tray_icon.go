package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"sshpanel/internal/i18n"
	relayNode "sshpanel/internal/relay/node"
)

type trayHooks struct {
	OnShow func()
	OnQuit func()
}

// trayStatusText formats the Windows tray tooltip and disabled menu status item
// for the current local Relay node state.
func trayStatusText(st relayNode.AgentStatus) (tooltip string, menuLabel string) {
	if !st.Running {
		return "SSHPanel", i18n.T("app.tray.menu_stopped")
	}
	switch st.State {
	case "connected":
		return i18n.T("app.tray.tip_connected"), i18n.T("app.tray.menu_connected")
	case "connecting":
		return i18n.T("app.tray.tip_connecting"), i18n.T("app.tray.menu_connecting")
	case "reconnecting":
		return i18n.T("app.tray.tip_reconnecting"), i18n.T("app.tray.menu_reconnecting")
	case "external":
		if st.ExternalPID > 0 {
			return i18n.T("app.tray.tip_external"), i18n.T("app.tray.menu_external_pid", "pid", st.ExternalPID)
		}
		return i18n.T("app.tray.tip_external"), i18n.T("app.tray.menu_external")
	case "revoked":
		return i18n.T("app.tray.tip_revoked"), i18n.T("app.tray.menu_revoked")
	default:
		return i18n.T("app.tray.tip_running"), i18n.T("app.tray.menu_running")
	}
}

// resizePNGForTray downscales a PNG image (e.g. the embedded 1024x1024 appicon.png)
// to a square RGBA PNG suitable for Windows CreateIconFromResourceEx (<= 256px).
func resizePNGForTray(pngBytes []byte, size int) ([]byte, error) {
	if size <= 0 || size > 256 {
		size = 32
	}
	src, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, err
	}
	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, fmt.Errorf("empty icon image")
	}
	if srcW == size && srcH == size {
		return pngBytes, nil
	}

	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		y0 := bounds.Min.Y + (y*srcH)/size
		y1 := bounds.Min.Y + ((y+1)*srcH)/size
		if y1 <= y0 {
			y1 = y0 + 1
		}
		if y1 > bounds.Max.Y {
			y1 = bounds.Max.Y
		}
		for x := 0; x < size; x++ {
			x0 := bounds.Min.X + (x*srcW)/size
			x1 := bounds.Min.X + ((x+1)*srcW)/size
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if x1 > bounds.Max.X {
				x1 = bounds.Max.X
			}
			var rSum, gSum, bSum, aSum, count uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					r, g, b, a := src.At(sx, sy).RGBA()
					rSum += uint64(r)
					gSum += uint64(g)
					bSum += uint64(b)
					aSum += uint64(a)
					count++
				}
			}
			if count == 0 {
				continue
			}
			// RGBA() returns alpha-premultiplied 16-bit channels; un-premultiply for NRGBA.
			a16 := aSum / count
			if a16 == 0 {
				dst.SetNRGBA(x, y, color.NRGBA{})
				continue
			}
			r8 := uint8(((rSum / count) * 255) / a16)
			g8 := uint8(((gSum / count) * 255) / a16)
			b8 := uint8(((bSum / count) * 255) / a16)
			a8 := uint8(a16 >> 8)
			dst.SetNRGBA(x, y, color.NRGBA{R: r8, G: g8, B: b8, A: a8})
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
