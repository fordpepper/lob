# lob

Move files and text between devices with no internet and no Wi-Fi. One small binary; every other device just uses a browser.

    lob                      # receive into the current folder
    lob photo.jpg notes/     # also offer files or folders (folders download as a zip)
    lob -o ~/Downloads       # choose where received files go
    lob beam file.txt        # no link at all: play a file as QR codes in the terminal
    lob beam -t "some text"

## Links, fastest first

- **USB cable**: plug the phone in and turn on *USB tethering* (Settings, Hotspot & tethering). This needs no Wi-Fi or mobile data, and runs at tens of MB/s.
- **Bluetooth**: pair the devices, turn on *Bluetooth tethering* on the phone, and connect the PC to it. It's slow but needs no cable.
- **Wi-Fi, hotspot or Ethernet** also work.

lob prints a QR code and a link for each link it has, labelled USB, Bluetooth and so on. When you plug in a cable later, the new link is printed as it comes up. Open it on the other device to send files, send text both ways, or download anything shared.

## Beam (no link at all)

Beam sends data from a screen to a camera as a stream of QR codes.

1. **Line up.** The first code stays still, at the same size as every code that follows. The catching side says *Lined up* once it can read it, and shows how many codes a second it manages.
2. **Stream.** Every code is new: a fountain code (XOR mixes of blocks, decoded by Gaussian elimination) means *any* codes will do, in any order, so missed or torn frames cost only their share of time. The catcher needs barely more codes than the data fills.
3. **Save.** Several files can go in one beam; small ones go first, and each can be saved the moment it's complete. A file still coming in can be saved up to the part already caught.

Code sizes: 0.8, 1.4, 2 or 2.8 KB per code (QR versions 20, 27, 33, 40, level L, base45 in alphanumeric mode). Speeds: 5 to 30 codes a second, switched only on display refreshes so a camera never catches half of one code over another. At 2.8 KB and 30 codes a second that's up to ~80 KB/s; real speed depends on the camera, light and how steady you hold it.

- Send from the page (**Beam**) or the terminal: `lob beam [-size 20] [-fps 10] files...`. Enter starts and pauses.
- Catch on the page (**Catch**). Decoding runs zxing-cpp (WebAssembly) in background workers. Browsers allow the camera only on https or localhost, so on a phone catch from **https://fordpepper.github.io/lob/**: open it once and it is cached for good, works offline, and can be installed as an app.

## Build

`./build.sh` puts static binaries in `dist/` for Linux (amd64, arm64, arm), Android arm64 (runs in Termux), Windows and macOS. `web/` is embedded into the binary and is also a standalone PWA that can be served from any https host.

No sounds. lob doesn't announce itself on the network, and the link carries a random token.
Bundled: Archivo (OFL), zxing-wasm (MIT) with zxing-cpp (Apache-2.0), qrcode-generator (MIT, patched with a fixed-mask fast path).
