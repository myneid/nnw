# nnw — terminal news reader

Read RSS and Atom on **Linux or macOS** without a cloud account. The experimental portable edition stores articles locally. The original Swift reader is still available below.

nnw was inspired by [NetNewsWire](https://netnewswire.com/), an open-source RSS reader for Mac, iPhone, and iPad. The portable edition can also sync with NetNewsWire through a Mac. [View NetNewsWire’s source on GitHub](https://github.com/Ranchero-Software/NetNewsWire).

![Portable reader with three sample articles](portable/preview.svg)

## Get started with the portable reader

From the repository root with Go 1.23 or newer:

```sh
cd portable
go build -o nnw-portable .
./nnw-portable
```

Press **F**, type **a** and press Return to subscribe, or **i** and Return to import OPML. Enter **q** to return, then press **r** to refresh. Use **j/k** to browse and **s** to star a story.

For packaged builds, choose the archive for your OS (darwin = macOS) and CPU (amd64 = Intel/AMD, arm64 = Apple silicon or ARM Linux). Compare its SHA-256 to the release checksum before extracting. Run the extracted `./nnw-portable` from a terminal. Mac packages are not notarized.

[Portable setup, keyboard shortcuts and sync options](portable/README.md)

## Original macOS reader

Local Swift terminal reader for one active NetNewsWire iCloud account on macOS.
Open the Mac app for initial imports and syncing; saved articles work with it closed. The terminal may need macOS Automation consent.
Build with sh build.sh (Xcode command line tools); leave bridge.applescript beside nnw.
Run nnw --demo for sample data, nnw --read-only for no writes, or nnw for normal use.

- Tab: choose a feed or folder with j/k or arrows, then Enter.
- u unread, a all, * starred. / search titles and feeds, Enter finish, Esc clear.
- j/k or arrows to move, g/G top/bottom. Enter or right to read (automatically marks read).
- h, left or Esc returns. Space/b page. n opens the next unread story.
- m toggles read, s toggles star. q quits. R reloads local app data in the list.
- The current list stays stable as flags change. Reapply the filter to prune it.
- NetNewsWire handles iCloud sync. The reader uses a private local store. R does not force iCloud. While both apps are open, nnw reloads the local list every 15 minutes, including in read-only mode. A manual reload resets the timer. No timer runs in demo or offline mode.
- Live changes are real. --read-only --check tests loading and opening without writes.

Split reader
- At 72 columns or wider, headlines appear left and the highlighted article previews right. The first preview and each newly highlighted story are marked read when readable text loads, except in --read-only. Press m to undo without moving. Enter/right focuses the article. h/left returns to headlines. Tab shows feeds on demand.
- Narrow screens show a single pane. Use Enter to open, h to return.
- Kitty graphics: one lead image, from NetNewsWire or the first HTML image. Embedded data images display locally. External HTTPS images load automatically in previews. No redirects; 6 MB and 5 s limits. --no-images disables graphics.
- nnw --demo shows a local mountain scene with a yellow sun on a Kitty-capable terminal. tmux needs allow-passthrough on.

Demo starts with RGB blocks. Press v to toggle Kitty and blocks. Normal mode defaults to Kitty; use nnw --blocks for RGB.

Kitty uses Unicode cell placement. nnw --demo --kitty starts in that mode; --direct-kitty selects the older direct placement.

Publisher images
- When the feed supplies no image, nnw can retrieve the HTTPS article page and read its Open Graph or Twitter image metadata. No JavaScript, cookies or redirects. The image can be hosted on a different CDN.
- Highlighting a story automatically requests its image or publisher page in the background, even in --read-only mode. Press i to retry. --images is still accepted. Use --no-images to disable all image loading and publisher requests.

Kitty mode uses a larger centered article headline. --plain-title keeps selectable terminal text while retaining photos.

Offline reading
- Run nnw normally. A cached list appears immediately. When NetNewsWire is running, nnw refreshes the list and saves unread and starred feed bodies in the background. Browsing other stories saves those too. Truncated feeds stay truncated. No direct NetNewsWire database access.
- nnw --status reports cached unread/starred counts and pending flags. nnw --prepare fills gaps from the saved headline list. nnw --cache-all walks the entire saved list, which can take a long time. Neither command fetches publisher pages or replays changes.
- nnw --offline explicitly disables AppleScript and publisher requests. Previously viewed lead images are reused when available. Normal mode still fetches images as you browse, even when the Mac app is closed. --no-images suppresses them.
- Flags are saved first, separately per article and flag. A normal reader session checks every five seconds for NetNewsWire to start. Both apps must overlap for replay. Leave nnw open until queued reaches zero. R retries unconfirmed changes. --read-only never replays or enqueues changes. --demo uses sample data.
- Replay targets the single active iCloud account by matching feed ID, article ID and title. Newer local intent replaces older pending intent for the same flag. A mismatch or failure leaves changes pending. NetNewsWire confirmation is not a phone sync receipt.
- ~/Library/Application Support/nnw stores metadata, article data, images and pending-v1.json privately on disk. No automatic removal. Keep the queue intact. The original ~/Library/Caches/nnw headline file is used only as a migration fallback.

Refresh: r requests NetNewsWire’s Refresh menu command (opens it hidden if needed), then reloads the list. Requires macOS Accessibility permission. R only reloads from the running app and retries pending flags. --offline blocks both. Slow feeds may arrive later; use R again.

## Portable reader (experimental)

See [portable/README.md](portable/README.md) for the separate Go reader, Linux builds, standalone feeds, Mac bridge and offline directory exchange. The Swift install is unchanged.
