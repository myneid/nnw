#!/bin/bash
# A slow NetNewsWire bridge must never freeze the keyboard: opening an article that is
# still being fetched reports progress and leaves the reader navigable.
set -eu
cd "$(dirname "$0")/.."
t=$(mktemp -d "$PWD/responsive-check.XXXXXX")
echo "$t"
trap 'tmux -L "resp$$" kill-server 2>/dev/null || true; rm -rf "$t"' EXIT
sed -e 's@FileManager.default.homeDirectoryForCurrentUser@URL(fileURLWithPath:"'"$t"'")@g' -e 's@/usr/bin/osascript@'"$t"'/fixture@' main.swift > "$t/main.swift"
sed -e 's@FileManager.default.homeDirectoryForCurrentUser@URL(fileURLWithPath:"'"$t"'")@g' -e 's/if forceOffline || demo {return false}/return !forceOffline \&\& !demo/' Offline.swift > "$t/Offline.swift"
swiftc -import-objc-header ui.h -Xcc "-I$(xcrun --show-sdk-path)/usr/include/libxml2" "$t/main.swift" Graphics.swift "$t/Offline.swift" -lncurses -lxml2 -o "$t/nnw"
cd "$t"
cat > fixture <<'EOF'
#!/bin/sh
if [ "$2" = list ]; then
  echo '[[],[["1","Feed",[["1","One",false,false,3],["2","Two",false,false,2],["3","Three",false,false,1]]]]]'
else
  sleep 5
  printf 'https://example.com/\n\n<p>%s body</p>' "$5"
fi
EOF
chmod +x fixture
tm(){ tmux -L "resp$$" "$@"; }
tm new-session -d -x 140 -y 41 './nnw --read-only --no-images'
sleep 1.5
tm capture-pane -p | grep -q '1/3' || { echo "FAIL: fixture list never loaded"; tm capture-pane -p | tail -5; exit 1; }

# Ask to open the first article. Its preview is five seconds away.
tm send-keys l
sleep 0.5
tm capture-pane -p | grep -q 'Loading article' || { echo "FAIL: expected a loading notice, not a frozen screen"; tm capture-pane -p | tail -5; exit 1; }

# The key loop must still be alive while that fetch is outstanding.
start=$(date +%s)
tm send-keys j
for _ in $(seq 12); do
  tm capture-pane -p | grep -q '2/3' && break
  sleep 0.25
done
spent=$(( $(date +%s) - start ))
tm capture-pane -p | grep -q '2/3' || { echo "FAIL: cursor never moved while a preview was in flight"; exit 1; }
[ "$spent" -le 2 ] || { echo "FAIL: cursor took ${spent}s to move; the fetch is still blocking the key loop"; exit 1; }

echo "refresh-responsive OK (cursor moved in ${spent}s)"
