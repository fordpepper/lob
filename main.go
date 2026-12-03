// lob: offline LAN file/text drop. One binary; other devices just use a browser.
package main

import (
	"archive/zip"
	"bufio"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"
)

//go:embed index.html
var page []byte

type item struct {
	ID   int    `json:"id"`
	Kind string `json:"kind"` // file | dir | text
	Name string `json:"name"`
	Size int64  `json:"size"`
	Text string `json:"text,omitempty"`
	path string
}

var (
	mu     sync.Mutex
	items  []*item
	subs   = map[chan struct{}]bool{}
	outDir string
)

func add(it *item) {
	mu.Lock()
	it.ID = len(items)
	items = append(items, it)
	for c := range subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
	mu.Unlock()
}

func get(id string) *item {
	i, err := strconv.Atoi(id)
	mu.Lock()
	defer mu.Unlock()
	if err != nil || i < 0 || i >= len(items) {
		return nil
	}
	return items[i]
}

func main() {
	flag.StringVar(&outDir, "o", ".", "folder for received files")
	port := flag.Int("p", 7878, "port (falls back to a random one if busy)")
	host := flag.String("host", "", "address to show in the link (auto-detected)")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, "usage: lob [-o dir] [-p port] [files or folders to offer...]\n\nOpen the printed link (or scan the QR) on any device on the same network or hotspot.\nType a line here and press Enter to send it as text.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	for _, a := range flag.Args() {
		st, err := os.Stat(a)
		if err != nil {
			fmt.Fprintln(os.Stderr, "lob:", err)
			os.Exit(1)
		}
		abs, _ := filepath.Abs(a)
		it := &item{Kind: "file", Name: filepath.Base(abs), Size: st.Size(), path: abs}
		if st.IsDir() {
			it.Kind, it.Name, it.Size = "dir", it.Name+".zip", dirSize(abs)
		}
		add(it)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "lob:", err)
		os.Exit(1)
	}

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", *port))
	if err != nil {
		ln, err = net.Listen("tcp", ":0")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "lob:", err)
		os.Exit(1)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	tok := token()
	base := "/" + tok + "/"

	ips := lanIPs()
	if *host != "" {
		ips = []string{*host}
	}
	if len(ips) == 0 {
		ips = []string{"127.0.0.1"}
	}
	url := fmt.Sprintf("http://%s:%d%s", ips[0], p, base)
	printQR(url)
	fmt.Println(" " + url)
	for _, ip := range ips[1:] {
		fmt.Printf(" http://%s:%d%s\n", ip, p, base)
	}
	od, _ := filepath.Abs(outDir)
	fmt.Printf(" saving to %s\n\n", od)

	go readStdin()

	mux := http.NewServeMux()
	mux.HandleFunc(base, func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, base)
		switch {
		case rest == "":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
		case rest == "events":
			events(w, r)
		case rest == "up" && r.Method == http.MethodPut:
			upload(w, r)
		case rest == "text" && r.Method == http.MethodPost:
			b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if s := strings.TrimSpace(string(b)); s != "" {
				add(&item{Kind: "text", Text: s, Size: int64(len(s))})
				fmt.Printf("← text: %s\n", s)
			}
		case rest == "all.zip":
			allZip(w)
		case strings.HasPrefix(rest, "f/"):
			download(w, r, strings.TrimPrefix(rest, "f/"))
		default:
			http.NotFound(w, r)
		}
	})
	srv := &http.Server{Handler: mux}
	fmt.Fprintln(os.Stderr, srv.Serve(ln))
}

func token() string {
	const a = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 6)
	rand.Read(b)
	for i := range b {
		b[i] = a[int(b[i])%len(a)]
	}
	return string(b)
}

func readStdin() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if s := strings.TrimSpace(sc.Text()); s != "" {
			add(&item{Kind: "text", Text: s, Size: int64(len(s))})
		}
	}
}

func events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	c := make(chan struct{}, 1)
	mu.Lock()
	subs[c] = true
	mu.Unlock()
	defer func() { mu.Lock(); delete(subs, c); mu.Unlock() }()
	c <- struct{}{}
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		case <-c:
			mu.Lock()
			b, _ := json.Marshal(items)
			mu.Unlock()
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
		fl.Flush()
	}
}

func upload(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(filepath.Clean("/" + r.URL.Query().Get("name")))
	if name == "/" || name == "." || name == "" {
		name = "file"
	}
	f, path, err := create(name)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	n, err := io.CopyBuffer(f, r.Body, make([]byte, 1<<20))
	f.Close()
	if err != nil {
		os.Remove(path)
		fmt.Printf("✗ %s (interrupted)\n", name)
		http.Error(w, err.Error(), 400)
		return
	}
	add(&item{Kind: "file", Name: filepath.Base(path), Size: n, path: path})
	fmt.Printf("← %s  %s\n", filepath.Base(path), human(n))
}

// create opens a new file in outDir without overwriting: "a.jpg", "a (1).jpg", ...
func create(name string) (*os.File, string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 0; ; i++ {
		n := name
		if i > 0 {
			n = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		p := filepath.Join(outDir, n)
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) {
			continue
		}
		return f, p, err
	}
}

func download(w http.ResponseWriter, r *http.Request, id string) {
	it := get(id)
	if it == nil || it.Kind == "text" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+pathEscape(it.Name))
	if it.Kind == "dir" {
		w.Header().Set("Content-Type", "application/zip")
		zw := zip.NewWriter(w)
		addDir(zw, it.path, strings.TrimSuffix(it.Name, ".zip"))
		zw.Close()
	} else {
		f, err := os.Open(it.path)
		if err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		defer f.Close()
		st, _ := f.Stat()
		http.ServeContent(w, r, it.Name, st.ModTime(), f)
	}
	if r.Header.Get("Range") == "" {
		fmt.Printf("→ %s  to %s\n", it.Name, remoteHost(r))
	}
}

func allZip(w http.ResponseWriter) {
	mu.Lock()
	list := append([]*item(nil), items...)
	mu.Unlock()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="lob.zip"`)
	zw := zip.NewWriter(w)
	for _, it := range list {
		switch it.Kind {
		case "file":
			addFile(zw, it.path, it.Name)
		case "dir":
			addDir(zw, it.path, strings.TrimSuffix(it.Name, ".zip"))
		}
	}
	zw.Close()
}

// Stored (uncompressed) zip entries: fast, and most big files are already compressed.
func addFile(zw *zip.Writer, path, name string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	h, _ := zip.FileInfoHeader(st)
	h.Name, h.Method = name, zip.Store
	if dst, err := zw.CreateHeader(h); err == nil {
		io.Copy(dst, f)
	}
}

func addDir(zw *zip.Writer, root, prefix string) {
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		addFile(zw, p, prefix+"/"+filepath.ToSlash(rel))
		return nil
	})
}

func dirSize(root string) (n int64) {
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if i, e := d.Info(); e == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return
}

func lanIPs() (out []string) {
	seen := map[string]bool{}
	addIP := func(ip net.IP) {
		if ip4 := ip.To4(); ip4 != nil && !ip4.IsLoopback() && !ip4.IsLinkLocalUnicast() && !seen[ip4.String()] {
			seen[ip4.String()] = true
			if ip4.IsPrivate() {
				out = append([]string{ip4.String()}, out...)
			} else {
				out = append(out, ip4.String())
			}
		}
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				addIP(n.IP)
			}
		}
	}
	// Android blocks interface listing for apps (Termux); ask the routing table instead.
	// UDP "dial" sends nothing.
	if len(out) == 0 {
		for _, t := range []string{"8.8.8.8:9", "192.168.43.1:9", "192.168.1.1:9", "10.0.0.1:9"} {
			if c, err := net.Dial("udp4", t); err == nil {
				addIP(c.LocalAddr().(*net.UDPAddr).IP)
				c.Close()
			}
		}
	}
	return
}

func printQR(s string) {
	c, err := qr.Encode(s, qr.L)
	if err != nil {
		return
	}
	black := func(x, y int) bool { return x >= 0 && y >= 0 && x < c.Size && y < c.Size && c.Black(x, y) }
	fmt.Println()
	for y := -2; y < c.Size+2; y += 2 {
		var b strings.Builder
		b.WriteString(" ")
		for x := -2; x < c.Size+2; x++ {
			// light-on-dark terminals: draw the light modules
			top, bot := !black(x, y), !black(x, y+1)
			switch {
			case top && bot:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bot:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		fmt.Println(b.String())
	}
}

func human(n int64) string {
	f := float64(n)
	for _, u := range []string{"B", "KB", "MB", "GB"} {
		if f < 1024 {
			return fmt.Sprintf("%.1f %s", f, u)
		}
		f /= 1024
	}
	return fmt.Sprintf("%.1f TB", f)
}

func pathEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func remoteHost(r *http.Request) string {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return h
}
