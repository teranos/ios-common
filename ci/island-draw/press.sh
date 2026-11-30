#!/usr/bin/env bash
# "immediate feedback on the activity itself on press"
# "and that screenshot should be all the proof i need in order to continue"
# 「[Opus 5.5] The island pressed on the lock screen by a UI test (UITests/PressTests.swift), once answered done and」
# 「[Opus 5.5] once refused, by a node on this Mac (node.py) that holds each press six seconds. Every photograph」
# 「[Opus 5.5] the test takes is exported to seen/. Run from ci/island-draw, after run.sh, with $UDID a booted iPhone.」
set -euxo pipefail
mkdir -p seen
for outcome in ok fail; do
  port=$([ "$outcome" = ok ] && echo 8951 || echo 8952)
  python3 node.py "$port" "$outcome" > "seen/$outcome-node.txt" 2>&1 &
  node=$!
  rm -rf "seen/$outcome.xcresult"
  status=0
  TEST_RUNNER_DRAW_NODE="http://127.0.0.1:$port" TEST_RUNNER_DRAW_OUTCOME="$outcome" \
    xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator \
    -destination "id=$UDID" -derivedDataPath dd-test -resultBundlePath "seen/$outcome.xcresult" -quiet \
    ENABLE_DEBUG_DYLIB=NO || status=$?
  kill "$node" || true
  # 「[Opus 5.5] The press reached the node, or it proved nothing.」
  grep -q -F "pressed /api/phones/action" "seen/$outcome-node.txt" || { echo "press.sh: the $outcome press never reached the node"; status=1; }
  xcrun xcresulttool export attachments --path "seen/$outcome.xcresult" --output-path "seen/$outcome-photographs" || true
  [ "$status" = 0 ] || { echo "press.sh: the $outcome press did not pass"; exit "$status"; }
done
xcrun simctl spawn "$UDID" log show --last 10m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/press-log.txt
grep -F "DRAW" seen/press-log.txt | tail -20
# 「[Opus 5.5] Refused, the tap opened the app on laye's Error, whole.」
grep -q -F "DRAW opened error title=nothing waits for did:key:zA at this laye" seen/press-log.txt
