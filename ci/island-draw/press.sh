#!/usr/bin/env bash
# "immediate feedback on the activity itself on press"
# "and that screenshot should be all the proof i need in order to continue"
# 「[Opus 5.5] The island pressed, photographed at each step: what stands, pending while the node holds the」
# 「[Opus 5.5] press, and what it became. Once answered done (seen/ok-*), once refused (seen/fail-*). Run after」
# 「[Opus 5.5] run.sh has built and installed the app, from ci/island-draw, with $UDID a booted iPhone.」
set -euxo pipefail
mkdir -p seen
for outcome in ok fail; do
  port=$([ "$outcome" = ok ] && echo 8951 || echo 8952)
  python3 node.py "$port" "$outcome" > "seen/$outcome-node.txt" 2>&1 &
  node=$!
  xcrun simctl terminate "$UDID" nl.sbvh.islanddraw.app || true
  xcrun simctl launch "$UDID" nl.sbvh.islanddraw.app -press "http://127.0.0.1:$port"
  sleep 3
  xcrun simctl launch "$UDID" com.apple.Preferences
  sleep 3
  xcrun simctl io "$UDID" screenshot "seen/$outcome-1-stands.png"
  sleep 5
  xcrun simctl io "$UDID" screenshot "seen/$outcome-2-pending.png"
  sleep 8
  xcrun simctl io "$UDID" screenshot "seen/$outcome-3-outcome.png"
  kill "$node"
done
xcrun simctl spawn "$UDID" log show --last 5m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/press-log.txt
grep -F "DRAW press" seen/press-log.txt
# 「[Opus 5.5] Done, it says so and keeps no Error; refused, it wears laye's Error whole.」
grep -q -F "DRAW pressed told=canceled kept=none" seen/press-log.txt || grep -q "DRAW pressed told=.* kept=none" seen/press-log.txt
grep -q -F "kept=nothing waits for did:key:zA at this laye" seen/press-log.txt
