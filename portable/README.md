# nnw portable — experimental reader

A second executable, not a replacement for the Swift app. Go 1.23+, no downloaded modules. Build from this directory. Requires a UTF-8 terminal and stty for interactive mode. SSH mode needs OpenSSH. No daemon or network listener is installed.

    go test ./...
    go build -o nnw-portable .
    python3 smoke.py
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o dist/nnw-linux-amd64 .
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o dist/nnw-linux-arm64 .

## Standalone

    ./nnw-portable --add https://example.org/feed.xml
    ./nnw-portable --add /absolute/path/to/local-feed.xml
    ./nnw-portable
    ./nnw-portable --offline --list

Repeat --add for additional subscriptions. Local RSS 2.0/Atom retains previously downloaded entries; read/star state is private. HTTPS publisher requests use public IPv4 only. Basic HTML-to-text conversion. No automatic pruning. With images enabled, the NetNewsWire bridge tries HTTPS feed metadata and then the publisher’s article metadata if the preview lacks an image. Use --no-images to skip these lookups.

## Controls and data

Press **W** (Shift+w) to load the publisher article in the preview pane. Press W again to cancel or return to the snippet. Moving to another story restores the feed view. The reader uses HTTPS, extracts formatted text without JavaScript or login cookies and reuses the Kitty lead image where available. Some sites return partial text or block access; the original URL remains in the footer. Successful extractions are stored locally in reader/ for offline use. --no-images still permits explicit W text requests; --offline never fetches.

The reader starts in Unread. Wheel over the list to browse without opening stories, click a headline to select it, or wheel over the article to scroll its text. Requires a terminal with SGR mouse reporting.

j/k or down/up select, space/b page, m toggle read, s toggle star, 1/a All (clears search and feed), 2/u Unread, 3/d Read, 4/* Starred (read and unread), f cycle views, Tab isolate current feed or release, / search titles and sources (empty to clear), r refresh, q quit. Opening a readable preview marks it read in every view unless --read-only. Unread keeps opened rows visible for backtracking; their dots and the unread count update immediately. Press m to undo or 2 to rebuild the unread list. --kitty requests direct Kitty images (JPEG, GIF, PNG); --no-images disables. Nearby images cache in the background. Large graphical headlines use optional pango-view on PATH. Use --plain-title for selectable titles. In tmux, enable allow-passthrough. Default Kitty mode uses Unicode placements; --direct-kitty skips them. Press v to toggle graphics or i to retry a missing preview. Live Blink/Mosh verification is pending.

Private stores live under ~/.local/share/nnw-portable by backend and endpoint. Use --store PATH to override. Never share this store, its device ID or a live database. Data and URLs are plaintext. One writer per store. Flags save locally. The NetNewsWire backend also flushes pending flags every three seconds. Other sync points are at startup, r, 15-minute refresh, or normal quit. --sync runs once; --sync --every 15m repeats instead of opening the UI. Stop before opening that store interactively. --offline only uses private data, including queued edits. --read-only skips new edits and outbound flag replay; it still refreshes the cache. Use the same backend and host/path when reopening offline.

To seed an empty store, add --import-swift "/path/to/copy/of/nnw" --offline --sync. The importer reads headlines-v1.json, .article and PNG files from the Swift Application Support/nnw directory. It does NOT import pending changes, subscription management or the NetNewsWire database. Local import is a snapshot, not a subscription. Never point --data-dir or --store at the Swift directory.

## Mac and SSH

Open NetNewsWire with one active iCloud account. Allow Automation if macOS asks. For a local read-only test:

    ./nnw-portable --backend netnewswire --read-only --no-images

For remote access, install the Mac executable as ~/.local/bin/nnw-portable on the Mac. Use a trusted, already authenticated SSH alias with a verified host key (e.g. over Tailscale). Test from Linux:

    ./nnw-portable --backend remote --server mac-mini --read-only --no-images
    ./nnw-portable --backend remote --server mac-mini --offline

The remote command invokes --serve over SSH stdio. No TCP API. Only allow trusted users: this account can read subscriptions and change flags. SSH sessions may need separate macOS Automation approval. Remove --read-only to enable changes. The Mac must be online with NetNewsWire running to exchange data. Article text is requested on first view. A Mac confirmation is not a receipt from iCloud. Publisher previews and SSH calls are synchronous and can pause navigation.

## Directory exchange

Use one Mac publisher and one private store per client. Create a new, trusted, private exchange directory mirrored by your own transport. All writers can change flags; do not expose it publicly. On Mac:

    ./nnw-portable --publish --data-dir "$HOME/nnw-exchange" --limit 20 --every 15m

On Linux, using the corresponding mirrored path:

    ./nnw-portable --backend directory --data-dir "$HOME/nnw-exchange" --read-only

The publisher exports snapshot.json with headlines, past previews and up to --limit new bodies per pass. Images are referenced, not bundled. Clients publish out-DEVICE.json and retain edits until the next snapshot confirms them. Only the Mac writes the snapshot. Old outboxes are ignored via sequence acknowledgments. Preserve this directory and its history. Do not roll back snapshots or clone a device store. Never use two publishers. Concurrent edits to the same flag resolve by processing order, not wall time. A rejected article edit blocks later edits for that device; errors require attention. Re-run after resolving the cause. No transport, scheduler or Mac login configuration is created automatically.

## Experimental Fever adapter

    # Supply NNW_FEVER_KEY through your environment, not a CLI argument.
    ./nnw-portable --backend freshrss --server https://example.org/api/fever.php --read-only

Fixture-tested only. Start read-only. Uses the latest server page and retains older local records. No full-history paging or refresh of older flags outside that page. Confirm server compatibility before enabling writes. This backend is independent of iCloud.

## Testing scope

The embedded bridge is a copy of ../bridge.applescript; a test checks parity. The test suite exercises parsing, persistence, per-device queues, duplicate delivery, rejected changes, fake SSH and simulated Fever responses. No live flag writes in tests. smoke.py drives the local executable through a private PTY.

## First launch and subscriptions

Launch nnw-portable without arguments. Press uppercase F to manage local feeds. Type a command and press Return: a to add an HTTPS URL or absolute local file, i to import OPML, e to export a new OPML file, or a feed number to pause/resume updates without losing old stories. Use n/p for pages. Type q and Return, then press r in the reader to fetch. Offline mode never fetches.

    ./nnw-portable --import-opml subscriptions.opml
    ./nnw-portable --feeds
    ./nnw-portable --sync
    ./nnw-portable --export-opml new-backup.opml

Import does not contact publishers. It flattens folders, skips non-HTTPS URLs and duplicates, and accepts up to 8 MiB. Review imported feeds before syncing. Export includes paused subscriptions but not pause state, local paths, or reading history. It refuses to overwrite files. Feed URLs may contain private tokens; keep exports private.

## Packaging

Run sh package.sh to build four archives in dist/packages with SHA256SUMS. Verify with sha256sum -c SHA256SUMS or shasum -a 256 -c SHA256SUMS alongside all four archives. Mac builds are not notarized. CI runs tests on macOS and Linux; pushing a portable-v* tag creates a draft for review, not a public release.

NetNewsWire and SSH readers warm the next two and previous article in the current filtered list. Background previews never change flags. With Kitty enabled, one neighboring photo loads at a time, with a second slot reserved for selection. Offline mode skips preloading.
