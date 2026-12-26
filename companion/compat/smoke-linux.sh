#!/usr/bin/env bash
# Exercise the real webview and the Go binding without connecting hardware.
set -eu
version="$(python -c 'import json; print(json.load(open("wails.json"))["info"]["productVersion"])')"
"./build/bin/ThumbyGB-$version" &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
window="$(timeout 25 xdotool search --sync --onlyvisible --all --pid "$pid" --name 'ThumbyGB' | head -1)"
title="$(xdotool getwindowname "$window")"
echo "Window title is $title"
test "$title" = "ThumbyGB $version"
# Choose file is the first focusable control once the companion is ready.
xdotool windowfocus --sync "$window"
for attempt in {1..10}; do
  sleep 1
  xdotool key Tab Return
  if timeout 2 xdotool search --sync --onlyvisible --name "^Choose a Game Boy ROM$" >/dev/null; then
    xdotool key Escape
    echo "Opened the native game file picker"
    exit 0
  fi
done
echo "The game picker did not open" >&2
exit 1
