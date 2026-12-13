#!/usr/bin/env bash
# The island drawn in the iPhone Simulator. Run from ci/island-draw with $UDID
# a booted iPhone: builds the host (project.yml), launches it, reads from the
# system log that the island's Live Activity started and stands active, puts
# the app in the background so the island is what is drawn, and keeps a
# screenshot of it in seen/.
set -euxo pipefail

# 「[Fable 5.2] What is drawn of laye is what laye's own code says: island-cases.json, written by laye's」
# 「[Fable 5.2] island.rs and held to it by a test there, fetched at this commit. Nothing of it is typed here.」
LAYE=3612e697f6590f430713879dca421c6f7be66a23
curl -fsSL "https://raw.githubusercontent.com/Ground-Institute/laye/$LAYE/crates/laye-front/island-cases.json" -o App/island-cases.json
CASES=$(jq length App/island-cases.json)
jq -r '.[] | "\(.event): \(.case)"' App/island-cases.json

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
# 「[Fable 5.2] The lock screen, each of laye's cases in turn: a UI test (Lock/) starts the app with the case,」
# 「[Fable 5.2] locks the iPhone and holds it locked while a screenshot is kept, in seen/case-<n>.png. The」
# 「[Opus 5.5] Simulator's renderer says nothing of how it laid the island out, so the picture is what shows it.」
for n in $(seq 0 $((CASES - 1))); do
  TEST_RUNNER_CASE=$n xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
    -only-testing:IslandDrawLock/Lock/testACaseIsDrawnLocked \
    -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > "seen/case-$n.txt" 2>&1 &
  TESTING=$!
  for i in $(seq 1 90); do
    grep -q -F "testACaseIsDrawnLocked]' started" "seen/case-$n.txt" && break
    sleep 10
  done
  grep -q -F "testACaseIsDrawnLocked]' started" "seen/case-$n.txt"
  # 「[Fable 5.2] Started, sent home, locked and allowed: about twenty-five seconds of the test's own. The end」
  # 「[Fable 5.2] leaves a minute after it is said, so its picture is taken within that minute.」
  sleep 35
  xcrun simctl io "$UDID" screenshot "seen/case-$n.png"
  wait "$TESTING"
done
xcrun simctl spawn "$UDID" log show --last 15m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/cases-log.txt
for n in $(seq 0 $((CASES - 1))); do
  grep -F "DRAW case=$n event=" seen/cases-log.txt
done
# 「[Fable 5.2] The picture the node mails (QNTX server/ci_island.go takes seen/lock.png): the cases side by」
# 「[Fable 5.2] side, in laye's order, as printed above.」
magick $(for n in $(seq 0 $((CASES - 1))); do echo "seen/case-$n.png"; done) +append -resize 50% seen/lock.png

grep -q -F "DRAW case=1 event=update name=two messages wait started" seen/log.txt
grep -q -F "DRAW standing=1 states=active says=Say in one sentence" seen/log.txt

# "Can't you just use ci for it."
# 「[Opus 5.5] The node's alerting move (App/alerting-move.json), alerting 25 seconds after the app starts」
# 「[Opus 5.5] the island of Sentry (DrawApp.swift). First with the app in the background, unlocked, then」
# 「[Opus 5.5] locked. Screenshots came 6 to 18 seconds apart (run 48618052417): each run is recorded whole,」
# 「[Opus 5.5] in seen/alert-open.mp4 and seen/alert-locked.mp4, with the log lines that time it. What the」
# 「[Opus 5.5] Simulator draws of an alert, if anything, is what the recordings show.」
# 「[Opus 5.5] Run 48624478392 began recording at 19:38:37, after the alert at 19:38:26: recording starts」
# 「[Opus 5.5] first now, and each step's time is written to seen/alert-open-steps.txt.」
# 「[Opus 5.5] A fixed wait does not show the capture began (CodeRabbit on #24): recordVideo says "Recording」
# 「[Opus 5.5] started" once it captures, and nothing is launched until it says so. Run 48624478392: it said so」
# 「[Opus 5.5] 11 and 26 seconds after it was launched; within 60 seconds, or the draw fails.」
# 「[Opus 5.5] A recording still running when the draw exits, on a failure too, is stopped and waited」
# 「[Opus 5.5] for, so its mp4 is finished: a failing run keeps its video (CodeRabbit on #24).」
RECORDING=
stopRecording() {
  [ -n "$RECORDING" ] || return 0
  kill -INT "$RECORDING" 2>/dev/null || true
  wait "$RECORDING" || true
  RECORDING=
}
trap stopRecording EXIT
record() {
  xcrun simctl io "$UDID" recordVideo --codec=h264 --force "$1" > "$1.said" 2>&1 &
  RECORDING=$!
  for i in $(seq 1 120); do
    grep -q "Recording started" "$1.said" && return 0
    sleep 0.5
  done
  cat "$1.said"
  echo "recordVideo did not say it started recording $1 within 60 seconds" >&2
  exit 1
}
record seen/alert-open.mp4
echo "recording $(date -u +%H:%M:%S.%N)" > seen/alert-open-steps.txt
xcrun simctl launch --terminate-running-process "$UDID" nl.sbvh.islanddraw.app alert open
echo "launched $(date -u +%H:%M:%S.%N)" >> seen/alert-open-steps.txt
sleep 5
xcrun simctl launch "$UDID" com.apple.Preferences
echo "preferences $(date -u +%H:%M:%S.%N)" >> seen/alert-open-steps.txt
# 「[Opus 5.5] With Settings in front, the update returned only when the background time ran out:」
# 「[Opus 5.5] 48631881642 told 20:01:05.932, ran out 20:01:23.079, alerted 20:01:24.074, the island drawn」
# 「[Opus 5.5] open over Settings at about 20:01:24.9; 48633515371 told 20:29:17.667, ran out 20:29:34.040,」
# 「[Opus 5.5] and the recording was stopped at 20:29:36, before anything was drawn after it. 70 seconds.」
sleep 70
cat seen/alert-open-steps.txt
stopRecording
xcrun simctl spawn "$UDID" log show --last 2m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/alert-open.txt
cat seen/alert-open.txt

record seen/alert-locked.mp4
xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -only-testing:IslandDrawLock/Lock/testTheAlertLightsTheLockedIsland \
  -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > seen/alert-locked.txt 2>&1 &
TESTING=$!
for i in $(seq 1 90); do
  grep -q -F "testTheAlertLightsTheLockedIsland]' started" seen/alert-locked.txt && break
  sleep 5
done
grep -q -F "testTheAlertLightsTheLockedIsland]' started" seen/alert-locked.txt
wait "$TESTING"
stopRecording
xcrun simctl spawn "$UDID" log show --last 3m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/alert-locked-log.txt
cat seen/alert-locked-log.txt

# 「[Opus 5.5] Each run by its own name: the open run's lines never pass for the locked run's.」
grep -q -F "DRAW alert run=open told event=update title=the batch was not sent body=anthropic answered 529: overloaded" seen/alert-open.txt
# 「[Opus 5.5] Whether the open run's update returns is what seen/alert-open.mp4 shows; it is not asked here.」
grep "DRAW alerted run=open\|DRAW alert run=open not alerted" seen/alert-open.txt || true
grep -q -F "DRAW alert run=locked told event=update title=the batch was not sent body=anthropic answered 529: overloaded" seen/alert-locked-log.txt
grep -q -F "DRAW alerted run=locked" seen/alert-locked-log.txt
