package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"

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
		return "SSHPanel", "本机 Relay 节点：未运行"
	}
	switch st.State {
	case "connected":
		return "SSHPanel · 本机 Relay 节点在线", "本机 Relay 节点：在线"
	case "connecting":
		return "SSHPanel · 本机 Relay 节点连接中", "本机 Relay 节点：连接中..."
	case "reconnecting":
		return "SSHPanel · 本机 Relay 节点重连中", "本机 Relay 节点：重连中..."
	case "external":
		if st.ExternalPID > 0 {
			return "SSHPanel · sp-node 后台接管中", fmt.Sprintf("本机 Relay 节点：sp-node 接管 (PID %d)", st.ExternalPID)
		}
		return "SSHPanel · sp-node 后台接管中", "本机 Relay 节点：sp-node 接管"
	case "revoked":
		return "SSHPanel · Relay 节点凭证已吊销", "本机 Relay 节点：凭证已吊销"
	default:
		return "SSHPanel · 本机 Relay 节点运行中", "本机 Relay 节点：运行中"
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
