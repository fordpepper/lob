# lob

Offline LAN drop for files and text. It is one small binary. Every other device just uses a browser.

    lob                      # receive into the current folder
    lob photo.jpg notes/     # also offer files or folders (folders download as a zip)
    lob -o ~/Downloads       # choose where received files go

It prints a QR code and a link. Open that on any phone or computer on the same Wi-Fi or hotspot (no internet needed):

- **send files**: pick or drop files. They stream straight to disk, with no size limit.
- **text**: type text or a link on the page, or type a line in the terminal and press Enter. It shows up on every connected device.
- **shared**: everything offered or received, downloadable from any connected device. This means two phones can swap files through one lob.

The link has a random token, so other people on the network can't browse it. lob doesn't announce itself on the network, has no sounds, uses no external assets, and keeps nothing after you quit.

## Builds

`./build.sh` puts static binaries in `dist/` for Linux (amd64/arm64/arm), Android (arm64, run it in Termux), Windows and macOS.

On Android, phones can simply open the link in the browser. To make the phone the host, run `lob-android-arm64` in Termux (`termux-setup-storage`, then `lob -o ~/storage/downloads`).
