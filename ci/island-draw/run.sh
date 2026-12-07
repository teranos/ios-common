#!/usr/bin/env bash
# The island drawn in the iPhone Simulator. Run from ci/island-draw with $UDID
# a booted iPhone: builds the host (project.yml), launches it, reads from the
# system log that the island's Live Activity started and stands active, puts
# the app in the background so the island is what is drawn, and keeps a
# screenshot of it in seen/.
set -euxo pipefail

xcodegen generate
xcodebuild build -project IslandDraw.xcodeproj -scheme IslandDraw -configuration Release -sdk iphonesimulator \
  -destination "id=$UDID" -derivedDataPath dd -quiet ENABLE_DEBUG_DYLIB=NO
APP=dd/Build/Products/Release-iphonesimulator/IslandDraw.app

xcrun simctl install "$UDID" "$APP"
xcrun simctl launch "$UDID" nl.sbvh.islanddraw.app
sleep 10
# In the background, what stands is drawn on the island and the lock screen.
xcrun simctl launch "$UDID" com.apple.Preferences
sleep 5

mkdir -p seen
xcrun simctl io "$UDID" screenshot seen/island.png
xcrun simctl spawn "$UDID" log show --last 5m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/log.txt
# 「[Opus 5.5] Everything the app's and the island's processes said, and how each ended where it」
# 「[Opus 5.5] crashed, kept beside the screenshot: an app that says nothing is otherwise a guess.」
xcrun simctl spawn "$UDID" log show --last 5m --style compact \
  --predicate 'process == "IslandDraw" OR process == "IslandWidget" OR eventMessage CONTAINS "islanddraw"' > seen/process.txt
cp "$HOME"/Library/Logs/DiagnosticReports/Island*.ips seen/ 2>/dev/null || echo "no crash report of the app or the island" > seen/crashes.txt
grep -F "DRAW" seen/log.txt

# "i get to see a live simulated pic of it sent via mail"
# 「[Opus 5.5] The lock screen, where the island draws a kept Error whole: a UI test (Lock/) starts the app,」
# 「[Opus 5.5] locks the iPhone and holds it locked while it is kept, in seen/lock.png. The Simulator's」
# 「[Opus 5.5] renderer says nothing of how it laid the island out, so the picture is what shows it.」
xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > seen/lock.txt 2>&1 &
TESTING=$!
for i in $(seq 1 90); do
  grep -q -F "testTheIslandIsDrawnLocked]' started" seen/lock.txt && break
  sleep 10
done
grep -q -F "testTheIslandIsDrawnLocked]' started" seen/lock.txt
# 「[Opus 5.5] Started, sent home, locked and allowed: about thirty seconds of the test's own.」
sleep 40
xcrun simctl io "$UDID" screenshot seen/lock.png
wait "$TESTING"

grep -q -F "DRAW started" seen/log.txt
grep -q -F "DRAW standing=1 states=active says=2 wait" seen/log.txt
# 「[Opus 5.5] It stands wearing the press not done it keeps.」
grep -q -F "DRAW kept=warn hops=3" seen/log.txt
