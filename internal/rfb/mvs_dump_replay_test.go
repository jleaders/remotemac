package rfb

// Offline replay of a capture written by recordMVS (REMOTEMAC_MVS_DUMP).
// Run with REMOTEMAC_DUMP=<capture> [REMOTEMAC_PREFIX=<n>]
// [REMOTEMAC_OUT=<png>] go test ./internal/rfb/ -run TestReplayMVSDump -v
// PREFIX decodes only the first n rectangles, for bisecting the rectangle
// that first garbles the frame.

import (
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"os"
	"strconv"
	"testing"

	"github.com/nekohasekai/open-screen-sharing/internal/bgra"
)

func TestReplayMVSDump(t *testing.T) {
	path := os.Getenv("REMOTEMAC_DUMP")
	if path == "" {
		t.Skip("REMOTEMAC_DUMP not set")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 20 || string(data[:12]) != "MVS-DUMP v1\n" {
		t.Fatalf("bad dump header: %d bytes", len(data))
	}
	width := int(binary.BigEndian.Uint32(data[12:16]))
	height := int(binary.BigEndian.Uint32(data[16:20]))
	limit := -1
	if value := os.Getenv("REMOTEMAC_PREFIX"); value != "" {
		if limit, err = strconv.Atoi(value); err != nil {
			t.Fatal(err)
		}
	}
	framebuffer := bgra.New(width, height)
	decoders := &decoders{}
	offset := 20
	seen := 0
	for offset+12 <= len(data) {
		payloadLength := int(binary.BigEndian.Uint32(data[offset : offset+4]))
		x := int(binary.BigEndian.Uint16(data[offset+4 : offset+6]))
		y := int(binary.BigEndian.Uint16(data[offset+6 : offset+8]))
		w := int(binary.BigEndian.Uint16(data[offset+8 : offset+10]))
		h := int(binary.BigEndian.Uint16(data[offset+10 : offset+12]))
		offset += 12
		if offset+payloadLength > len(data) {
			t.Fatalf("record %d truncated: want %d payload bytes, %d left", seen, payloadLength, len(data)-offset)
		}
		payload := data[offset : offset+payloadLength]
		offset += payloadLength
		if limit >= 0 && seen >= limit {
			break
		}
		seen++
		if err := decoders.decodeMVS(payload, x, y, w, h, framebuffer); err != nil && !errors.Is(err, errMVSDeferred) {
			t.Fatalf("rectangle %d at %d,%d %dx%d: %v", seen, x, y, w, h, err)
		}
	}
	if err := decoders.flushMVS(framebuffer, func(Rectangle) {}); err != nil {
		t.Fatalf("flushMVS: %v", err)
	}
	out := os.Getenv("REMOTEMAC_OUT")
	if out == "" {
		out = "/tmp/replay.png"
	}
	file, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	raster := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			source := y*framebuffer.Stride + x*4
			target := y*raster.Stride + x*4
			raster.Pix[target+0] = framebuffer.Pix[source+2]
			raster.Pix[target+1] = framebuffer.Pix[source+1]
			raster.Pix[target+2] = framebuffer.Pix[source+0]
			raster.Pix[target+3] = 255
		}
	}
	if err := png.Encode(file, raster); err != nil {
		t.Fatal(err)
	}
	t.Logf("decoded %d of %d rectangles into %s", seen, limit, out)
}
