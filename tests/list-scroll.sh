#!/bin/bash
# The keyboard cursor must sit near the middle of the story list, and the list must
# stop scrolling once the last story is on screen.
set -eu
cd "$(dirname "$0")/.."
sh build.sh nnw
tm(){ tmux -L "scroll$$" "$@"; }
# tmux keeps one row for its own status line, so -y 41 gives the reader 40 rows:
# 36 body rows at stride 4, so 9 stories fit and the middle slot is the fifth.
# --read-only keeps the status line showing position instead of "marked read" notes.
tm new-session -d -x 140 -y 41 './nnw --demo --read-only --no-images'
trap 'tm kill-server 2>/dev/null || true' EXIT
sleep 1

# Columns 1-35 are the story list; the reader pane repeats the headline and must not match.
row(){ tm capture-pane -p | cut -c1-35 | sed 's/[[:space:]]*$//' | grep -n "Sample story $1\$" | head -1 | cut -d: -f1; }

tm send-keys a
sleep 0.4
tm capture-pane -p | grep -qE '[^0-9]1/40  DEMO' || { echo "FAIL: expected 40 stories"; exit 1; }
[ "$(row 1)" = 4 ] || { echo "FAIL: first story should start at the top, got row $(row 1)"; exit 1; }

# Walk down past the middle. The cursor parks in the fifth slot and the list scrolls under it.
for _ in $(seq 20); do tm send-keys j; done
sleep 0.6
tm capture-pane -p | grep -q '21/40  DEMO' || { echo "FAIL: expected cursor on story 21"; exit 1; }
[ "$(row 21)" = 20 ] || { echo "FAIL: cursor should hold the middle slot (row 20), got row $(row 21)"; exit 1; }
[ "$(row 17)" = 4 ] || { echo "FAIL: list should have scrolled to story 17, got row $(row 17)"; exit 1; }

# At the end the list stops: story 40 is the bottom row, not re-centred.
tm send-keys G
sleep 0.6
tm capture-pane -p | grep -q '40/40  DEMO' || { echo "FAIL: G should select the last story"; exit 1; }
[ "$(row 40)" = 36 ] || { echo "FAIL: last story should be the bottom row (36), got row $(row 40)"; exit 1; }
[ "$(row 32)" = 4 ] || { echo "FAIL: last page should start at story 32, got row $(row 32)"; exit 1; }

echo "list-scroll OK"
