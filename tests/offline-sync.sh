#!/bin/bash
set -eu
cd "$(dirname "$0")/.."
t=$(mktemp -d "$PWD/offline-check.XXXXXX")
echo "$t"
sed 's@FileManager.default.homeDirectoryForCurrentUser@URL(fileURLWithPath:"'"$t"'")@g' main.swift > "$t/main.swift"
sed -e 's@FileManager.default.homeDirectoryForCurrentUser@URL(fileURLWithPath:"'"$t"'")@g' -e 's/if forceOffline || demo {return false}/return !forceOffline \&\& !demo/' Offline.swift > "$t/Offline.swift"
swiftc -O -import-objc-header ui.h -Xcc "-I$(xcrun --show-sdk-path)/usr/include/libxml2" "$t/main.swift" Graphics.swift "$t/Offline.swift" -lncurses -lxml2 -o "$t/nnw"
cd "$t"
cat > bridge.applescript <<EOF
on run argv
set op to item 1 of argv
if op is "list" then return "[[],[[\\"1\\",\\"Feed\\",[[\\"1\\",\\"First\\",false,false,1],[\\"2\\",\\"Second\\",false,false,2]]]]]"
if op is "preview" then return "https://example.invalid/" & linefeed & linefeed & (item 4 of argv) & " saved body"
do shell script "echo " & quoted form of op & " >> '$t/log'; test -f '$t/allow'"
if op is "read" then return "true:false"
if op is "star" then return "false:true"
error "unexpected write"
end run
EOF
python3 -u - <<'PY'
import subprocess as s,os,time,pathlib,json
P=pathlib.Path
def tm(*a):return s.check_output(['tmux','-L','offline'+str(os.getpid()),*a]).decode()
def start(mode):
 tm('new-session','-d','-x','140','-y','38','./nnw --no-images '+mode);time.sleep(1.4)
def wait(text):
 for _ in range(40):
  frame=tm('capture-pane','-p')
  if text in frame:return
  time.sleep(.1)
 raise AssertionError((text,frame[:500],frame[-200:]))
def quit():tm('send-keys','q');time.sleep(.4)
def pending():return json.loads(P('Library/Application Support/nnw/pending-v1.json').read_text())
start('--read-only');wait('Second saved body');quit()
start('--offline');wait('Second saved body');tm('send-keys','s','s','s');wait('2 queued');quit()
assert sorted(x['op'] for x in pending().values())==['read','star']
start('--offline');wait('First saved body');wait('3 queued');quit()
start('--read-only');wait('3 queued');quit()
assert not P('log').exists()
print('PASS offline bodies, persisted flags, coalescing, no read-only writes')
start('');wait('3 queued');quit()
assert len(pending())==3 and P('log').exists()
P('allow').touch()
start('');wait('0 unread');quit()
assert not pending() and sorted(P('log').read_text().split())==['read','read','read','read','star','star']
print('PASS failed changes retained; confirmed replay drained all three changes')
PY
