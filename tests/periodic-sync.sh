#!/bin/bash
set -eu
cd "$(dirname "$0")/.."
t=$(mktemp -d "$PWD/offline-check.XXXXXX")
echo "$t"
sed -e 's@FileManager.default.homeDirectoryForCurrentUser@URL(fileURLWithPath:"'"$t"'")@g' -e 's/15 \* 60/2/' -e 's@/usr/bin/osascript@'"$t"'/fixture@' main.swift > "$t/main.swift"
sed -e 's@FileManager.default.homeDirectoryForCurrentUser@URL(fileURLWithPath:"'"$t"'")@g' -e 's/if forceOffline || demo {return false}/return !forceOffline \&\& !demo/' -e 's/checkAt=Date().addingTimeInterval(5)/checkAt=Date().addingTimeInterval(0.2)/' Offline.swift > "$t/Offline.swift"
swiftc -import-objc-header ui.h -Xcc "-I$(xcrun --show-sdk-path)/usr/include/libxml2" "$t/main.swift" Graphics.swift "$t/Offline.swift" -lncurses -lxml2 -o "$t/nnw"
cd "$t"
cat > fixture <<'EOF'
#!/bin/sh
if [ "$2" = list ]; then
  echo list >> calls
  if [ -f ready ]; then
    echo '[[],[["1","Feed",[["1","Original",false,false,2],["2","Incoming",false,false,1]]]]]'
  else
    echo '[[],[["1","Feed",[["1","Original",false,false,2]]]]]'
  fi
else
  printf 'local\n\n%s body' "$5"
fi
EOF
chmod +x fixture
tm(){ tmux -L "sync$$" "$@"; }
tm new-session -d -x 140 -y 40 './nnw --read-only --no-images'
trap 'tm send-keys q || true' EXIT
sleep 1
tm capture-pane -p | grep 'Original body'
touch ready
sleep 2.3
frame=$(tm capture-pane -p)
echo "$frame" | grep 'Incoming'
echo "$frame" | grep 'Original body'
test "$(wc -l < calls)" -eq 2
tm send-keys q
sleep .4
tm new-session -d -x 140 -y 40 './nnw --offline --read-only --no-images'
sleep 3
tm capture-pane -p | grep 'Incoming'
test "$(wc -l < calls)" -eq 2
echo 'PASS idle reload, preserved selection, no offline fetch'
