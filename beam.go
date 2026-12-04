package main

// Beam: send files or text with no link at all, as a stream of QR codes for a camera to catch.
// The frame format and fountain code mirror web/lib/beam.js and web/lib/fountain.js exactly
// (the receiving side lives only in the web page). Keep them in step.

import (
	"bufio"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	mrand "math/rand/v2"
	"mime"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"rsc.io/qr"
)

const b45 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

// QR version -> bytes per frame at level L in alphanumeric mode. Every frame is exactly this
// long, so every code has the same size.
var beamSizes = map[int]int{20: 832, 27: 1421, 33: 2006, 40: 2864}

const beamHead, beamMagic = 14, 0xB2

// whiten XORs bytes from 4 on with a fixed keystream (as in beam.js), so padding and plain
// text come out as noise instead of stripes.
func whiten(b []byte) []byte {
	r := mulberry(0x10B0B2)
	for i := 4; i < len(b); i++ {
		b[i] ^= byte(r())
	}
	return b
}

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

// mulberry32, as prng() in fountain.js.
func mulberry(seed uint32) func() uint32 {
	s := seed
	return func() uint32 {
		s += 0x6D2B79F5
		t := s
		t = (t ^ t>>15) * (t | 1)
		t ^= t + (t^t>>7)*(t|61)
		return t ^ t>>14
	}
}

func fountainIndices(k int, seed uint32, deg int) []int {
	if seed < uint32(k) {
		return []int{int(seed)}
	}
	deg = max(1, min(deg, k))
	r, out, seen := mulberry(seed), make([]int, 0, deg), map[int]bool{}
	for len(out) < deg {
		if i := int(r() % uint32(k)); !seen[i] {
			seen[i] = true
			out = append(out, i)
		}
	}
	return out
}

func fountainDegree(k int) int {
	if k <= 64 {
		d := 0
		for range k {
			if mrand.IntN(2) == 1 {
				d++
			}
		}
		return max(1, d)
	}
	return 10 + int(mrand.Float64()*math.Max(31, float64(k)/20))
}

type encoder struct {
	k, b   int
	blocks [][]byte
	next   uint32
}

func newEncoder(data []byte, b int) *encoder {
	e := &encoder{k: max(1, (len(data)+b-1)/b), b: b}
	for i := range e.k {
		blk := make([]byte, b)
		copy(blk, data[min(i*b, len(data)):min((i+1)*b, len(data))])
		e.blocks = append(e.blocks, blk)
	}
	return e
}

func (e *encoder) symbol() (seed uint32, deg int, data []byte) {
	seed = e.next
	e.next++
	if seed < uint32(e.k) {
		return seed, 1, e.blocks[seed]
	}
	deg, data = fountainDegree(e.k), make([]byte, e.b)
	for _, i := range fountainIndices(e.k, seed, deg) {
		for j, v := range e.blocks[i] {
			data[j] ^= v
		}
	}
	return
}

type beamFile struct {
	name, mime string
	data       []byte
}

type sender struct {
	size, totalK, n, m, plain int
	sid                       uint16
	encs                      []*encoder
	sent, order               []int // order: plain pass goes smallest file first
	meta                      []string
}

func newSender(files []beamFile, version int, text bool) (*sender, error) {
	size := beamSizes[version]
	if size == 0 {
		return nil, fmt.Errorf("code size must be one of 20, 27, 33, 40")
	}
	var sid [2]byte
	rand.Read(sid[:])
	s := &sender{size: size, sid: binary.BigEndian.Uint16(sid[:])}
	list := []any{}
	for _, f := range files {
		e := newEncoder(f.data, size-beamHead)
		s.encs, s.sent, s.totalK = append(s.encs, e), append(s.sent, 0), s.totalK+e.k
		list = append(list, []any{f.name, len(f.data), f.mime})
	}
	for i := range s.encs {
		s.order = append(s.order, i)
	}
	sort.SliceStable(s.order, func(a, b int) bool { return s.encs[s.order[a]].k < s.encs[s.order[b]].k })
	t := 0
	if text {
		t = 1
	}
	js, _ := json.Marshal(map[string]any{"B": size - beamHead, "f": list, "t": t})
	per := size - 8
	parts := max(1, (len(js)+per-1)/per)
	if parts > 255 {
		return nil, fmt.Errorf("too many files to beam at once")
	}
	for p := range parts {
		b := s.head(0)
		chunk := js[p*per : min((p+1)*per, len(js))]
		b[4], b[5] = byte(p), byte(parts)
		binary.BigEndian.PutUint16(b[6:], uint16(len(chunk)))
		copy(b[8:], chunk)
		s.meta = append(s.meta, base45(whiten(b)))
	}
	return s, nil
}

func (s *sender) head(typ byte) []byte {
	b := make([]byte, s.size)
	b[0] = beamMagic
	binary.BigEndian.PutUint16(b[1:], s.sid)
	b[3] = typ
	return b
}

// weight gives a small file a bigger share of its first few mixed codes (see beam.js).
func (s *sender) weight(i int) float64 {
	k := float64(s.encs[i].k)
	if s.sent[i] < 2*s.encs[i].k+8 {
		return math.Max(k, float64(s.totalK)/16)
	}
	return k
}

func (s *sender) next() string {
	s.n++
	if (s.n-1)%24 == 0 {
		s.m++
		return s.meta[(s.m-1)%len(s.meta)]
	}
	fi := 0
	if s.plain < s.totalK {
		k, j := s.plain, 0
		s.plain++
		for k >= s.encs[s.order[j]].k {
			k -= s.encs[s.order[j]].k
			j++
		}
		fi = s.order[j]
	} else {
		for i := 1; i < len(s.encs); i++ {
			if float64(s.sent[i])/s.weight(i) < float64(s.sent[fi])/s.weight(fi) {
				fi = i
			}
		}
	}
	s.sent[fi]++
	e := s.encs[fi]
	seed, deg, data := e.symbol()
	b := s.head(1)
	b[4], b[5], b[6], b[7] = byte(fi), byte(e.k>>16), byte(e.k>>8), byte(e.k)
	binary.BigEndian.PutUint32(b[8:], seed)
	binary.BigEndian.PutUint16(b[12:], uint16(deg))
	copy(b[beamHead:], data)
	return base45(whiten(b))
}

func beamMain(args []string) {
	fl := flag.NewFlagSet("beam", flag.ExitOnError)
	text := fl.String("t", "", "beam this text instead of files")
	fps := fl.Float64("fps", 10, "codes per second")
	size := fl.Int("size", 20, "code size: QR version 20, 27, 33 or 40 (needs a terminal 101, 129, 153 or 181 columns wide)")
	fl.Usage = func() {
		fmt.Fprint(os.Stderr, "usage: lob beam [-size 20] [-fps 10] files...\n       lob beam -t \"text\"\n\nOn the other device open lob, tap Catch, and point the camera at this terminal.\nThe first code stays still so you can line up the camera; press Enter to start.\n\n")
		fl.PrintDefaults()
	}
	fl.Parse(args)

	var files []beamFile
	var label string
	switch {
	case *text != "":
		files, label = []beamFile{{"text", "text/plain", []byte(*text)}}, "text"
	case fl.NArg() > 0:
		total := 0
		for _, p := range fl.Args() {
			data, err := os.ReadFile(p)
			if err != nil {
				fmt.Fprintln(os.Stderr, "lob:", err)
				os.Exit(1)
			}
			name := filepath.Base(p)
			files = append(files, beamFile{name, mime.TypeByExtension(filepath.Ext(name)), data})
			total += len(data)
		}
		label = fmt.Sprintf("%d files, %s", len(files), human(int64(total)))
		if len(files) == 1 {
			label = fmt.Sprintf("%s, %s", files[0].name, human(int64(total)))
		}
	default:
		fl.Usage()
		os.Exit(2)
	}
	s, err := newSender(files, *size, *text != "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "lob:", err)
		os.Exit(1)
	}

	enter := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			enter <- struct{}{}
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	fmt.Print("\x1b[?25l\x1b[2J")
	defer fmt.Print("\x1b[0m\x1b[?25h\n")
	frame := func(f, status string) {
		c, err := qr.Encode(f, qr.L)
		if err != nil {
			return
		}
		fmt.Printf("\x1b[H%s\x1b[K\n %s\x1b[K\n %s\x1b[K\n", qrText(c), "Beaming "+label, status)
	}
	secs := math.Ceil(float64(s.totalK) * 25 / 24 / *fps)
	for {
		frame(s.meta[0], fmt.Sprintf("Line up the other camera on this code, then press Enter to start. About %.0f s at %.0f codes a second.", secs, *fps))
		select {
		case <-stop:
			return
		case <-enter:
		}
		tick := time.NewTicker(time.Duration(float64(time.Second) / *fps))
	stream:
		for {
			pct := min(100, 100*s.n*24/25/max(1, s.totalK))
			frame(s.next(), fmt.Sprintf("%d%% shown. Every code is new; keep going until the other side says Caught. Enter pauses, Ctrl-C stops.", pct))
			select {
			case <-stop:
				tick.Stop()
				return
			case <-enter:
				break stream
			case <-tick.C:
			}
		}
		tick.Stop()
	}
}
