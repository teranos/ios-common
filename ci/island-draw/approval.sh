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
# 「[Opus 5.6] One install for all of them. Installed again while an island stands, iOS starts the app by itself, with」
# 「[Opus 5.6] no arguments, and the test met that one, or none (runs 51972326206 and 51975433645).」
xcodebuild test-without-building -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator \
  -destination "id=$UDID" -derivedDataPath dd-approval -only-testing:"IslandDrawLock/Approval" > seen/tests.txt 2>&1 ||
  { wrong=1; grep -F "error:" seen/tests.txt; }
grep -F -e "OPENED" -e "SMALL" -e "PRESSED" seen/tests.txt
xcrun simctl spawn "$UDID" log show --last 15m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/draw.log
grep -F "DRAW" seen/draw.log
# 「[Opus 5.6] Deny pressed, and nothing came of it in 20 seconds, in runs 52024958443 and 52029052645, on the machine and with」
# 「[Opus 5.6] the code that answered it before. What iOS itself did with the press is kept, whichever way it went.」
xcrun simctl spawn "$UDID" log show --last 15m --info --style compact --predicate \
  'eventMessage CONTAINS "PressDeny" OR eventMessage CONTAINS "LiveActivityIntent" OR (process == "IslandDraw" AND subsystem BEGINSWITH "com.apple.") OR (subsystem == "com.apple.appintents") OR (subsystem == "com.apple.runningboard" AND eventMessage CONTAINS "nl.sbvh.islanddraw.app")' \
  > seen/press.log
wc -l seen/press.log
grep -F "PressDeny" seen/press.log | head -20 | cut -c1-300
cp /tmp/island-approval/*.png seen/
for name in approval approval-sending approval-received approval-denied approval-silent; do
  dd-approval/measure "agreed/$name.png" "seen/$name.png" 1122 97 || wrong=1
done
for name in approval approval-sending approval-received; do
  dd-approval/measure "agreed/$name.png" "seen/over-$name.png" 1122 97 || wrong=1
done
dd-approval/measure agreed/approval-silent.png seen/cut-off.png 1122 97 || wrong=1
exit "$wrong"
