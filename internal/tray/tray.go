// Package tray turns monitor state into a tray icon colour and tooltip.
// Pure Go, so it is testable without a GUI.
package tray

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"

	"tunnelcontrol/internal/brand"
	"tunnelcontrol/internal/monitor"
)

// Colours used for the tray icon.
var (
	Green = color.RGBA{0x3f, 0xbf, 0x74, 0xff}
	Amber = color.RGBA{0xe0, 0xb2, 0x43, 0xff}
	Red   = color.RGBA{0xe5, 0x60, 0x4f, 0xff}
	Grey  = color.RGBA{0x8b, 0x93, 0xa1, 0xff}
)

// Status returns the icon colour and tooltip for a snapshot.
// A wrong project beats everything, then a down tunnel, then partial health; grey means nothing is wanted.
func Status(s monitor.Snapshot) (color.RGBA, string) {
	for _, t := range s.Tunnels {
		for _, f := range t.Forwards {
			if f.ExpectOK != nil && !*f.ExpectOK {
				return Red, fmt.Sprintf("WRONG PROJECT on port %d (%s)", f.Port, f.Project)
			}
		}
	}
	wanted, healthy, total := 0, 0, 0
	var worst string
	colour := Green
	for _, t := range s.Tunnels {
		if !t.Wanted {
			continue
		}
		wanted++
		switch t.State {
		case "down":
			return Red, fmt.Sprintf("%s: tunnel down, retrying", t.Name)
		case "starting":
			colour, worst = Amber, t.Name+": tunnel starting"
		}
		for _, f := range t.Forwards {
			if f.Disabled {
				continue
			}
			total++
			ok := f.Listening && (f.Expect == "" || f.Rojo)
			if ok {
				healthy++
			} else {
				colour = Amber
			}
		}
	}
	if wanted == 0 {
		return Grey, "No tunnels running"
	}
	if worst != "" {
		return colour, worst
	}
	if healthy == total {
		return Green, fmt.Sprintf("%d tunnel(s) up, %d of %d forwards healthy", wanted, healthy, total)
	}
	return Amber, fmt.Sprintf("%d tunnel(s) up, %d of %d forwards healthy", wanted, healthy, total)
}

// Icon draws the brand mark with a coloured status dot in the bottom-right corner,
// and wraps it as a 64x64 ICO with a PNG payload.
// Windows accepts PNG-compressed ICO entries from Windows Vista onwards.
func Icon(c color.RGBA) ([]byte, error) {
	const size = 64
	base, err := png.Decode(bytes.NewReader(brand.Icon64))
	if err != nil {
		return nil, fmt.Errorf("decode brand icon: %w", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), base, base.Bounds().Min, draw.Src)

	// Status dot: coloured disc with a dark ring so it reads on any taskbar.
	const dotR = 13.0
	centreX, centreY := float64(size)-dotR-1, float64(size)-dotR-1
	ring := color.RGBA{0x10, 0x13, 0x18, 0xff}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			d := math.Hypot(float64(x)+0.5-centreX, float64(y)+0.5-centreY)
			switch {
			case d <= dotR-3:
				img.SetRGBA(x, y, c)
			case d <= dotR:
				img.SetRGBA(x, y, ring)
			}
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		return nil, err
	}
	return wrapICO(pngBuf.Bytes(), size)
}

func wrapICO(payload []byte, size int) ([]byte, error) {
	var b bytes.Buffer
	for _, v := range []any{uint16(0), uint16(1), uint16(1)} { // reserved, type=icon, count=1
		if err := binary.Write(&b, binary.LittleEndian, v); err != nil {
			return nil, err
		}
	}
	b.WriteByte(byte(size))                                                            // width
	b.WriteByte(byte(size))                                                            // height
	b.WriteByte(0)                                                                     // palette size
	b.WriteByte(0)                                                                     // reserved
	for _, v := range []any{uint16(1), uint16(32), uint32(len(payload)), uint32(22)} { // planes, bpp, size, offset
		if err := binary.Write(&b, binary.LittleEndian, v); err != nil {
			return nil, err
		}
	}
	b.Write(payload)
	return b.Bytes(), nil
}
