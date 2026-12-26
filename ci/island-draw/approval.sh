#!/usr/bin/env bash
# "why not agree to a number"
# "like at least 97%"
# 「[Opus 5.6] An approval on $UDID in each way it stands, held to the pictures made of the one locked in」
# 「[Opus 5.6] (https://claude.ai/artifact/DVdERSj6rb7PVy7p4V53Wk), without the yellow rim: iOS cuts away what is drawn at」
# 「[Opus 5.6] the island's outer edge.」
set -uxo pipefail
xcodegen generate || exit 1
mkdir -p seen
rm -rf /tmp/island-approval
xcodebuild build-for-testing -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -derivedDataPath dd-approval ENABLE_DEBUG_DYLIB=NO > seen/build.txt 2>&1 || { grep -F "error:" seen/build.txt; tail -40 seen/build.txt; exit 1; }
swiftc -O measure.swift -o dd-approval/measure || exit 1
wrong=0
for one in OnTheIsland OverTheApp APressIsAnswered Locked; do
  xcodebuild test-without-building -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator \
    -destination "id=$UDID" -derivedDataPath dd-approval -only-testing:"IslandDrawLock/Approval/test$one" > "seen/$one.txt" 2>&1 ||
    { wrong=1; grep -F "error:" "seen/$one.txt"; }
  xcrun simctl spawn "$UDID" log show --last 4m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > "seen/$one.log"
  grep -F "DRAW" "seen/$one.log"
  grep -F "OPENED" "seen/$one.txt"
  # 「[Opus 5.6] Who opened the app, and with what, as the Simulator says it.」
  xcrun simctl spawn "$UDID" log show --last 4m --style compact \
    --predicate 'process == "runningboardd" AND eventMessage CONTAINS "nl.sbvh.islanddraw" AND eventMessage CONTAINS "aunch"' > "seen/$one-opened.log"
done
cp /tmp/island-approval/*.png seen/
for name in approval approval-sending approval-received approval-denied approval-silent; do
  dd-approval/measure "agreed/$name.png" "seen/$name.png" 1122 97 || wrong=1
done
for name in approval approval-sending approval-received; do
  dd-approval/measure "agreed/$name.png" "seen/over-$name.png" 1122 97 || wrong=1
done
exit "$wrong"
