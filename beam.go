package main

// Beam: send a file or text with no link at all, as a loop of QR codes for a camera to catch.
// Frame text (QR alphanumeric mode, so base45 packs ~97% efficiently):
//   LB1:<id>:<index>:<total>:<base45 payload>
// Frame 0 carries JSON metadata {n,s,m,t}; frames 1..total-1 carry the data in order.

import (
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"mime"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"rsc.io/qr"
)

const b45 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

// beamChunk is bytes per frame; with the header it lands on QR version 14 at level L,
// which phone cameras read easily off a screen. Keep in step with web/index.html.
const beamChunk = 450

func base45(b []byte) string {
	var s strings.Builder
	for i := 0; i+1 < len(b); i += 2 {
		n := int(b[i])<<8 | int(b[i+1])
		s.WriteByte(b45[n%45])
		s.WriteByte(b45[n/45%45])
		s.WriteByte(b45[n/2025])
	}
	if len(b)%2 == 1 {
		n := int(b[len(b)-1])
		s.WriteByte(b45[n%45])
		s.WriteByte(b45[n/45])
	}
	return s.String()
}

func beamFrames(name, mimeType string, data []byte, text bool) []string {
	id := make([]byte, 4)
	rand.Read(id)
	for i := range id {
		id[i] = b45[int(id[i])%36]
	}
	n := 1 + (len(data)+beamChunk-1)/beamChunk
	meta, _ := json.Marshal(map[string]any{"n": name, "s": len(data), "m": mimeType, "t": text})
	frames := []string{fmt.Sprintf("LB1:%s:0:%d:%s", id, n, base45(meta))}
	for i := 1; i < n; i++ {
		end := min(i*beamChunk, len(data))
		frames = append(frames, fmt.Sprintf("LB1:%s:%d:%d:%s", id, i, n, base45(data[(i-1)*beamChunk:end])))
	}
	return frames
}

func beamMain(args []string) {
	fl := flag.NewFlagSet("beam", flag.ExitOnError)
	text := fl.String("t", "", "beam this text instead of a file")
	fps := fl.Float64("fps", 6, "frames per second")
	fl.Usage = func() {
		fmt.Fprint(os.Stderr, "usage: lob beam [-fps n] file\n       lob beam -t \"text\"\n\nOn the other device open lob, tap Beam, then Catch, and point the camera at this terminal.\nBest for text, links and small files: about 2-4 KB/s.\n\n")
		fl.PrintDefaults()
	}
	fl.Parse(args)

	var frames []string
	var label string
	switch {
	case *text != "":
		frames, label = beamFrames("text", "text/plain", []byte(*text), true), "text"
	case fl.NArg() == 1:
		data, err := os.ReadFile(fl.Arg(0))
		if err != nil {
			fmt.Fprintln(os.Stderr, "lob:", err)
			os.Exit(1)
		}
		name := filepath.Base(fl.Arg(0))
		m := mime.TypeByExtension(filepath.Ext(name))
		frames, label = beamFrames(name, m, data, false), fmt.Sprintf("%s, %s", name, human(int64(len(data))))
	default:
		fl.Usage()
		os.Exit(2)
	}

	codes := make([]string, len(frames))
	for i, f := range frames {
		c, err := qr.Encode(f, qr.L)
		if err != nil {
			fmt.Fprintln(os.Stderr, "lob:", err)
			os.Exit(1)
		}
		codes[i] = qrText(c)
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	fmt.Print("\x1b[?25l\x1b[2J")
	defer fmt.Print("\x1b[0m\x1b[?25h\n")
	secs := math.Max(1, math.Ceil(float64(len(frames)) / *fps))
	tick := time.NewTicker(time.Duration(float64(time.Second) / *fps))
	defer tick.Stop()
	// The metadata frame comes back every 8 frames so a late camera starts quickly.
	for k, i := 0, 0; ; k++ {
		f := i
		if k%8 == 0 {
			f = 0
		} else {
			i = i%(len(frames)-1) + 1
			f = i
		}
		if len(frames) == 1 {
			f = 0
		}
		fmt.Printf("\x1b[H%s\x1b[K\n Beaming %s\x1b[K\n Frame %d of %d. One loop takes %.0f s. Ctrl-C stops.\x1b[K\n", codes[f], label, f+1, len(frames), secs)
		select {
		case <-stop:
			return
		case <-tick.C:
		}
	}
}
