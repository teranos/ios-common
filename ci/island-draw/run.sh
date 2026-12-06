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

# 「[Opus 5.5] Probe: which way the lock screen is drawn in a Simulator with nobody at it. Each way keeps」
# 「[Opus 5.5] its own screenshot, and what the widget's renderer said of how it laid the island out.」
renderer() {
  xcrun simctl spawn "$UDID" log show --last 3m --debug --info --style compact \
    --predicate 'process BEGINSWITH "WidgetRenderer"' > "seen/renderer-$1.txt" || true
  grep -c -F "nan" "seen/renderer-$1.txt" || true
}
# One: Simulator's own Device > Lock.
open -a Simulator --args -CurrentDeviceUDID "$UDID" || true
sleep 15
osascript -e 'tell application "System Events" to tell process "Simulator" to click menu item "Lock" of menu "Device" of menu bar 1' \
  > seen/lock-menu.txt 2>&1 || true
sleep 8
xcrun simctl io "$UDID" screenshot seen/lock-menu.png || true
renderer menu
# Two: a UI test that presses the lock button, held locked while it is seen.
xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > seen/lock-test.txt 2>&1 &
TESTING=$!
for i in $(seq 1 60); do
  grep -q -F "testTheIslandIsDrawnLocked]' started" seen/lock-test.txt && break
  sleep 10
done
sleep 30
xcrun simctl io "$UDID" screenshot seen/lock-test.png || true
renderer test
wait "$TESTING" || true
tail -30 seen/lock-test.txt

grep -q -F "DRAW started" seen/log.txt
grep -q -F "DRAW standing=1 states=active says=2 wait" seen/log.txt
# 「[Opus 5.5] It stands wearing the press not done it keeps.」
grep -q -F "DRAW kept=warn hops=3" seen/log.txt
