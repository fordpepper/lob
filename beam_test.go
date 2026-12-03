package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"rsc.io/qr"
)

// A full data frame must stay a QR version phones read easily off a screen.
func TestBeamFrameSize(t *testing.T) {
	fr := beamFrames("x.bin", "", bytes.Repeat([]byte{0xff}, beamChunk*3), false)
	for _, f := range fr {
		c, err := qr.Encode(f, qr.L)
		if err != nil {
			t.Fatal(err)
		}
		if v := (c.Size - 17) / 4; v > 15 {
			t.Fatalf("frame is QR version %d", v)
		}
	}
	t.Logf("version %d, %d frames", (func() int { c, _ := qr.Encode(fr[1], qr.L); return (c.Size - 17) / 4 })(), len(fr))
}

func TestBase45(t *testing.T) {
	// RFC 9285 examples
	for in, want := range map[string]string{"AB": "BB8", "Hello!!": "%69 VD92EX0", "base-45": "UJCLQE7W581"} {
		if got := base45([]byte(in)); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

// LOB_DUMP=dir writes terminal-beam frames as PNGs plus the source bytes, for decoding with the web catcher.
func TestDumpFrames(t *testing.T) {
	dir := os.Getenv("LOB_DUMP")
	if dir == "" {
		t.Skip()
	}
	data := make([]byte, 3000)
	for i := range data {
		data[i] = byte(i * 7 % 251)
	}
	os.WriteFile(filepath.Join(dir, "src.bin"), data, 0o644)
	for i, f := range beamFrames("src.bin", "", data, false) {
		c, _ := qr.Encode(f, qr.L)
		c.Scale = 6
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%02d.png", i)), c.PNG(), 0o644)
	}
}
