package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rsc.io/qr"
)

// Every frame of a stream has the same length, so every code is the same QR version.
func TestBeamFrameSize(t *testing.T) {
	for v := range beamSizes {
		s, err := newSender([]beamFile{{"a", "", []byte("hi")}, {"b", "", make([]byte, 50000)}}, v, false)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 60 {
			f := s.next()
			if i == 0 {
				f = s.meta[0]
			}
			c, err := qr.Encode(f, qr.L)
			if err != nil {
				t.Fatal(err)
			}
			if got := (c.Size - 17) / 4; got != v {
				t.Fatalf("v%d frame %d came out as version %d", v, i, got)
			}
		}
	}
}

func TestBase45(t *testing.T) {
	// RFC 9285 examples
	for in, want := range map[string]string{"AB": "BB8", "Hello!!": "%69 VD92EX0", "base-45": "UJCLQE7W581"} {
		if got := base45([]byte(in)); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

// LOB_DUMP=dir writes a terminal beam's frames (text, and a few as PNG) plus the source files,
// so the web catcher can be checked against them.
func TestDumpFrames(t *testing.T) {
	dir := os.Getenv("LOB_DUMP")
	if dir == "" {
		t.Skip()
	}
	a := []byte(strings.Repeat("terminal beam ", 400))
	b := make([]byte, 70000)
	for i := range b {
		b[i] = byte(i * 13 % 251)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), a, 0o644)
	os.WriteFile(filepath.Join(dir, "b.bin"), b, 0o644)
	s, _ := newSender([]beamFile{{"a.txt", "text/plain", a}, {"b.bin", "", b}}, 27, false)
	var frames []string
	for range 200 {
		frames = append(frames, s.next())
	}
	os.WriteFile(filepath.Join(dir, "frames.txt"), []byte(strings.Join(frames, "\n")), 0o644)
	for i, f := range frames[:3] {
		c, _ := qr.Encode(f, qr.L)
		c.Scale = 5
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d.png", i)), c.PNG(), 0o644)
	}
}
