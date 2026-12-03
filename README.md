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

Beam sends data from a screen to a camera as a loop of QR codes. The format is base45 in QR alphanumeric mode, and missed frames come round again. It runs at about 2 to 6 KB/s, which suits text, links and small files.

- Send from the terminal with `lob beam`, or from the page with the **Beam** button.
- Catch on the page with **Catch**. Browsers allow the camera only on https or localhost. So on a phone, catch from **https://fordpepper.github.io/lob/**. Open it once and it is cached for good: it works offline and can be installed as an app, or on the computer at `http://localhost:7878/<token>/`.

## Build

`./build.sh` puts static binaries in `dist/` for Linux (amd64, arm64, arm), Android arm64 (runs in Termux), Windows and macOS. `web/` is embedded into the binary and is also a standalone PWA that can be served from any https host.

No sounds. lob doesn't announce itself on the network, and the link carries a random token.
Bundled: Archivo (OFL), jsQR (Apache-2.0), qrcode-generator (MIT).
