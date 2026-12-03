#!/usr/bin/env bash
# Drives vidlet inside a detached tmux session, captures each screen as ANSI,
# then renders PNGs (docs/screenshots) and HTML fragments (site/shots).
#
# Needs: tmux, python3, Google Chrome, network access.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
WORK=$(mktemp -d)
OUTDIR=${VIDLET_SHOTS_OUTPUT:-$HOME/Downloads/vidlet}
CHROME=${CHROME:-"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"}
BIN="$ROOT/bin/vidlet"
COLS=112 ROWS=32

go build -o "$BIN" "$ROOT/cmd/vidlet"
printf 'set -g status off\n' > "$WORK/tmux.conf"
export TMUX_TMPDIR=$WORK

run() { # run <session> <theme> <args...>
  local s=$1 theme=$2; shift 2
  tmux -f "$WORK/tmux.conf" new-session -d -s "$s" -x $COLS -y $ROWS \
    "env -u TMUX TERM=xterm-256color COLORTERM=truecolor XDG_CONFIG_HOME=$WORK/cfg VIDLET_OUTPUT=$OUTDIR VIDLET_IMAGES=blocks $BIN --theme $theme $*"
}
cap()  { tmux capture-pane -e -p -t "$1" > "$WORK/$2.ans"; }
keys() { tmux send-keys -t "$@"; }

RICK=dQw4w9WgXcQ
ZOO=jNQXAC9IVRw

run a ember;                 sleep 1.2; cap a home
keys a "https://youtu.be/$RICK" Enter; sleep 5; cap a info
keys a j j j j j j j j j j j j j j; sleep .4; cap a info-description
keys a 2; sleep 3; cap a thumbnail
keys a 3; sleep 3; cap a transcript
keys a / n e v e r; sleep .5; cap a transcript-search
keys a Enter; sleep .2
keys a C-t; sleep .3; keys a Down Down Down Down Down Down Down Down; sleep .4; cap a themes
keys a Escape; tmux kill-session -t a

run b ember $ZOO; sleep 4
keys b 4; sleep .5; keys b Down Down Right Right; sleep .3; keys b Enter; sleep 7; cap b download
tmux kill-session -t b

run c tokyo-night $RICK; sleep 4; keys c 3; sleep 3; cap c theme-tokyo-night; tmux kill-session -t c
run d catppuccin $RICK;  sleep 4; cap d theme-catppuccin; tmux kill-session -t d

mkdir -p "$ROOT/docs/screenshots" "$ROOT/site/shots"
for f in "$WORK"/*.ans; do
  name=$(basename "$f" .ans)
  python3 "$ROOT/scripts/ansi2html.py" "$f" > "$WORK/$name.html"
  python3 "$ROOT/scripts/ansi2html.py" "$f" --fragment > "$ROOT/site/shots/$name.html"
  "$CHROME" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=2 \
    --window-size=1060,690 --default-background-color=00000000 \
    --screenshot="$ROOT/docs/screenshots/$name.png" "file://$WORK/$name.html" >/dev/null 2>&1
  echo "✓ $name"
done
rm -f "$OUTDIR"/"Me at the zoo"*
rm -rf "$WORK"
