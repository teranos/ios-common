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
mkdir -p seen
# 「[Opus 5.5] The screen recorded whole, from the app's launch until the lock test is done, in seen/drawing.mp4:」
# 「[Opus 5.5] a screenshot taken before the Simulator drew, or a launch it refused, is seen as it happened.」
xcrun simctl io "$UDID" recordVideo --codec=h264 --force seen/drawing.mp4 > seen/drawing.txt 2>&1 &
RECORDING=$!
sleep 2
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

# 「[Opus 5.5] Taken off before each UI test installs its own: installed over while its Live Activity stands,」
# 「[Opus 5.5] the activity ends and the system launches the app in the background for that end, and the」
# 「[Opus 5.5] test's own launch of it is then killed with it and gets no process (run 50672552649,」
# 「[Opus 5.5] seen/lock-process.txt: "Activity ended" at 20:14:45.227, "terminate for debugging launch request"」
# 「[Opus 5.5] at 20:14:45.663, "did not return a process handle nor launch error" at 20:14:46.048).」
# 「[Opus 5.5] Taken off, the app lost its leave to show Live Activities, and the next tests drew the system's」
# 「[Opus 5.5] "Allow Live Activities from IslandDraw?" instead (run 50686823214). Its activities are ended」
# 「[Opus 5.5] instead, and it is stopped, so nothing stands for the install to end.」
uninstalled() {
  xcrun simctl launch --terminate-running-process "$UDID" nl.sbvh.islanddraw.app end
  sleep 5
  xcrun simctl terminate "$UDID" nl.sbvh.islanddraw.app || true
  sleep 2
}

# 「[Opus 5.6] Waits for the UI test in $TESTING: $1 its name, $2 what it said. One that ended in an error of its own」
# 「[Opus 5.6] (run 51897788702: 65, and the log did not say why) is said here and run once more; twice, the draw fails.」
# 「[Opus 5.6] These tests only take pictures: what is on them is compared below, whichever of the two runs took them.」
again() {
  wait "$TESTING" && return 0
  grep -E "error:|failed|Failed" "$2" | head -20 || true
  uninstalled
  xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
    -only-testing:"IslandDrawLock/Lock/$1" -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > "$2" 2>&1 && return 0
  tail -60 "$2"
  return 1
}

# "i get to see a live simulated pic of it sent via mail"
# 「[Opus 5.5] The lock screen, where the island draws a kept Error whole: a UI test (Lock/) starts the app,」
# 「[Opus 5.5] locks the iPhone and holds it locked while it is kept, in seen/lock.png. The Simulator's」
# 「[Opus 5.5] renderer says nothing of how it laid the island out, so the picture is what shows it.」
uninstalled
xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -only-testing:IslandDrawLock/Lock/testTheIslandIsDrawnLocked \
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
tested=0
wait "$TESTING" || tested=$?
kill -INT "$RECORDING"
wait "$RECORDING" || true
# 「[Opus 5.5] What the Simulator said of the app while the lock test ran, kept before a failed test stops this.」
xcrun simctl spawn "$UDID" log show --last 10m --style compact \
  --predicate 'process == "IslandDraw" OR process == "IslandWidget" OR eventMessage CONTAINS "islanddraw"' > seen/lock-process.txt
[ "$tested" -eq 0 ] || { grep -E "error:|failed|Failed" seen/lock.txt | head -20 || true; echo "the lock test ended $tested (seen/lock.txt, seen/lock-process.txt, seen/drawing.mp4)"; exit "$tested"; }

grep -q -F "DRAW started" seen/log.txt
grep -q -F "DRAW standing=1 states=active says=2 wait" seen/log.txt
# 「[Opus 5.5] It stands wearing the press not done it keeps.」
grep -q -F "DRAW kept=warn hops=3" seen/log.txt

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
BEHIND=$(xcrun simctl launch --terminate-running-process "$UDID" nl.sbvh.islanddraw.app alert open | tr -d " " | cut -d: -f2)
echo "launched $(date -u +%H:%M:%S.%N)" >> seen/alert-open-steps.txt
# 「[Opus 5.6] Settings goes in front once the app said its island started, not after a fixed wait: in run 51886753599」
# 「[Opus 5.6] it started 7 seconds after the launch, and never told the alert.」
for i in $(seq 1 30); do
  xcrun simctl spawn "$UDID" log show --last 1m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/alert-open.txt
  grep -q -F "DRAW alert run=open started" seen/alert-open.txt && break
  sleep 1
done
sleep 3
xcrun simctl launch "$UDID" com.apple.Preferences
echo "preferences $(date -u +%H:%M:%S.%N)" >> seen/alert-open-steps.txt
# 「[Opus 5.5] With Settings in front, the update returned only when the background time ran out:」
# 「[Opus 5.5] 48631881642 told 20:01:05.932, ran out 20:01:23.079, alerted 20:01:24.074, the island drawn」
# 「[Opus 5.5] open over Settings at about 20:01:24.9; 48633515371 told 20:29:17.667, ran out 20:29:34.040,」
# 「[Opus 5.5] and the recording was stopped at 20:29:36, before anything was drawn after it. 70 seconds.」
sudo python3 raised.py "$BEHIND" 70 2> seen/alert-open-raised.txt &
RAISING=$!
sleep 70
wait "$RAISING" || cat seen/alert-open-raised.txt
cat seen/alert-open-steps.txt
stopRecording
xcrun simctl spawn "$UDID" log show --last 3m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/alert-open.txt
cat seen/alert-open.txt
# 「[Opus 5.6] What iOS did with the app behind Settings.」
xcrun simctl spawn "$UDID" log show --info --last 3m --style compact \
  --predicate 'process == "runningboardd" AND eventMessage CONTAINS "app<nl.sbvh.islanddraw.app"' > seen/alert-open-held.txt
grep -F -e "darwin role" -e "expire soon" seen/alert-open-held.txt | cut -c1-240 || true

record seen/alert-locked.mp4
uninstalled
xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -only-testing:IslandDrawLock/Lock/testTheAlertLightsTheLockedIsland \
  -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > seen/alert-locked.txt 2>&1 &
TESTING=$!
for i in $(seq 1 90); do
  grep -q -F "testTheAlertLightsTheLockedIsland]' started" seen/alert-locked.txt && break
  sleep 5
done
grep -q -F "testTheAlertLightsTheLockedIsland]' started" seen/alert-locked.txt
again testTheAlertLightsTheLockedIsland seen/alert-locked.txt
stopRecording
xcrun simctl spawn "$UDID" log show --last 3m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/alert-locked-log.txt
cat seen/alert-locked-log.txt

# 「[Opus 5.5] Each run by its own name: the open run's lines never pass for the locked run's.」
# 「[Opus 5.6] An alert that was not told fails the draw at its end, so the pictures are still made and compared.」
differs=0
grep -q -F "DRAW alert run=open told event=update title=the batch was not sent body=anthropic answered 529: overloaded" seen/alert-open.txt || differs=1
# 「[Opus 5.5] Whether the open run's update returns is what seen/alert-open.mp4 shows; it is not asked here.」
grep "DRAW alerted run=open\|DRAW alert run=open not alerted" seen/alert-open.txt || true
grep -q -F "DRAW alert run=locked told event=update title=the batch was not sent body=anthropic answered 529: overloaded" seen/alert-locked-log.txt || differs=1
grep -q -F "DRAW alerted run=locked" seen/alert-locked-log.txt || differs=1


# "How am I supposed to believe your proposal is what im getting?"
# 「[Fable 5.2] The island of Sentry's month as the node starts it (App/shade-start.json), locked, kept in」
# 「[Fable 5.2] seen/shade.png: the picture agreed to before the node's change is merged.」
uninstalled
xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -only-testing:IslandDrawLock/Lock/testTheShadeIsDrawnLocked \
  -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > seen/shade.txt 2>&1 &
TESTING=$!
for i in $(seq 1 90); do
  grep -q -F "testTheShadeIsDrawnLocked]' started" seen/shade.txt && break
  sleep 5
done
grep -q -F "testTheShadeIsDrawnLocked]' started" seen/shade.txt
again testTheShadeIsDrawnLocked seen/shade.txt
cp /tmp/island-locked/shade.png seen/
xcrun simctl spawn "$UDID" log show --last 3m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/shade-log.txt
cat seen/shade-log.txt
grep -q -F "DRAW shade started" seen/shade-log.txt
grep -q -F "rows=4 shows=1" seen/shade-log.txt

# "ok, this one is _locked in_ as another possible configuration of the island."
# 「[Opus 5.5] Just text, locked, kept in seen/lock-text.png beside the picture locked in.」
uninstalled
xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -only-testing:IslandDrawLock/Lock/testTheTextIsDrawnLocked \
  -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > seen/text.txt 2>&1 &
TESTING=$!
for i in $(seq 1 90); do
  grep -q -F "testTheTextIsDrawnLocked]' started" seen/text.txt && break
  sleep 5
done
grep -q -F "testTheTextIsDrawnLocked]' started" seen/text.txt
again testTheTextIsDrawnLocked seen/text.txt
cp /tmp/island-locked/lock-text.png seen/
xcrun simctl spawn "$UDID" log show --last 3m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/text-log.txt
grep -q -F "DRAW text started" seen/text-log.txt

# 「[Opus 5.5] A Choice, locked, kept in seen/lock-choice.png beside the picture locked in.」
uninstalled
xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -only-testing:IslandDrawLock/Lock/testTheChoiceIsDrawnLocked \
  -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > seen/choice.txt 2>&1 &
TESTING=$!
for i in $(seq 1 90); do
  grep -q -F "testTheChoiceIsDrawnLocked]' started" seen/choice.txt && break
  sleep 5
done
grep -q -F "testTheChoiceIsDrawnLocked]' started" seen/choice.txt
again testTheChoiceIsDrawnLocked seen/choice.txt
cp /tmp/island-locked/lock-choice.png seen/
xcrun simctl spawn "$UDID" log show --last 3m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/choice-log.txt
# 「[Opus 5.5] Run 50682262397: the Choice's app logged the start without "choice", and no process log covered it.」
xcrun simctl spawn "$UDID" log show --last 3m --style compact \
  --predicate 'process == "IslandDraw" OR process == "IslandWidget" OR eventMessage CONTAINS "islanddraw"' > seen/choice-process.txt
grep -q -F "DRAW choice started" seen/choice-log.txt

# "This version I accept."
# 「[Fable 5.2] The expanded island, held open by a long press (Lock/, testTheIslandIsDrawnExpanded): the island of」
# 「[Fable 5.2] Sentry's month and each configuration of slot 4, a picture each in seen/expanded-*.png. The screen is」
# 「[Fable 5.2] also kept every three seconds while it runs, in seen/expanding/, should the test keep none.」
# 「[Opus 5.6] The Choice's activity is ended first, as before each other test: in runs 51877016550 and 51889902046」
# 「[Opus 5.6] it stood, and the first picture was twice the same island that is not Sentry's (37462 pixels).」
uninstalled
rm -rf /tmp/island-expanded
mkdir -p seen/expanding
xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -only-testing:IslandDrawLock/Lock/testTheIslandIsDrawnExpanded \
  -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > seen/expanded.txt 2>&1 &
TESTING=$!
for i in $(seq 1 90); do
  grep -q -F "testTheIslandIsDrawnExpanded]' started" seen/expanded.txt && break
  sleep 5
done
grep -q -F "testTheIslandIsDrawnExpanded]' started" seen/expanded.txt
at=0
while kill -0 "$TESTING" 2>/dev/null; do
  xcrun simctl io "$UDID" screenshot "seen/expanding/$(printf %03d "$at").png" > /dev/null 2>&1 || true
  at=$((at + 1))
  sleep 3
done
again testTheIslandIsDrawnExpanded seen/expanded.txt
xcrun simctl spawn "$UDID" log show --last 10m --style compact --predicate 'subsystem == "nl.sbvh.islanddraw"' > seen/expanded-log.txt
grep -F "DRAW" seen/expanded-log.txt || true
cp /tmp/island-expanded/expanded-*.png seen/ || echo "the test kept no picture in /tmp/island-expanded" > seen/expanded-none.txt
ls seen

# "It want it to not budge not change , it will be rhia shape forever"
# "Yes"
# 「[Fable 5.2] Each picture drawn is the one agreed to on 13 December 2026 (agreed/, of run 49140288541), pixel for」
# 「[Fable 5.2] pixel (same.swift): the part of the screen inside the expanded island, and inside the lock screen's」
# 「[Fable 5.2] card. Every one is compared before the draw fails, so one run says all that differ.」
# 「[Opus 5.6] One that differs is printed, 1206 by 700 from the row given, so the log says what was drawn.」
# 「[Opus 5.6] The row is 1 at the top: sips takes 0 0 as the middle.」
printed() {
  sips -c 700 1206 --cropOffset "$2" 0 "$1" --out /tmp/differs.png > /dev/null
  { set +x; } 2> /dev/null
  echo "PICTURE $1"
  base64 -b 4000 -i /tmp/differs.png | sed 's/^/B64 /'
  echo "END $1"
  set -x
}
same() {
  swift same.swift "$1" "$2" "$3" "$4" ${5:+"$5"} && return 0
  differs=1
  printed "$2" "$([ "$4" -gt 1800 ] && echo 1800 || echo 1)"
}
# 「[Opus 5.6] The iPhone's own wallpaper stands in one of two places behind the locked card, the same one for a whole」
# 「[Opus 5.6] run, with "Swipe up to open" under it or without (runs 51889902046 and 51893821480): the card and every」
# 「[Opus 5.6] letter on it are the same in both. A locked picture is held to the agreed one of either place.」
locked() {
  swift same.swift "agreed/$1-2.png" "$2" 90 2052 16 || same "agreed/$1.png" "$2" 90 2052 16
}
# "i think that one actually worked good enough to lock in."
# 「[Opus 5.6] agreed/expanded-speaks-*.png are run 51944478222's.」
for name in sentry four-1 four-2 four-3 four-4 choice text message speaks-two speaks-holds speaks-opened; do
  same "agreed/expanded-$name.png" "seen/expanded-$name.png" 95 93
done
# "For example, this breaks axiom"
# 「[Opus 5.6] No text over a line, in any of them; message-cut is drawn for this, and has no agreed picture.」
swift slots.swift 41 41 seen/expanded-*.png || differs=1
# 「[Fable 5.2] The lock screen's card is the system's material over the wallpaper, and no two runs draw it the」
# 「[Fable 5.2] same: against run 49140288541's, run 49145364372 drew 20706 of its 252396 pixels 1 step of 255」
# 「[Fable 5.2] away and none further, and run 49149240396 drew 12376 more than 1 away and none more than 4. The」
# 「[Fable 5.2] five expanded pictures were the same to the pixel in all three. So the island is held to the」
# 「[Fable 5.2] pixel, and the card to within 16 steps: the faintest thing drawn on it, a line on the hour, is」
# 「[Fable 5.2] about 50 from its ground, so nothing drawn can move or go unseen. 16 is chosen, not measured.」
# "have it not display data from slots other than 1 on lock"
# "accepted"
# 「[Opus 5.5] Slot 1 alone: the one card, lit, at the same place for each.」
# 「[Opus 5.6] agreed/lock-*.png are run 51881911760's, lock-*-2.png run 51893821480's, cut at 90, 2052.」
locked lock-sentry seen/shade.png
# "ok, this version is _locked in_"
# 「[Opus 5.5] A Choice: agreed/expanded-choice.png is run 50323646760's, held to the picture locked in」
# 「[Opus 5.5] (https://claude.ai/artifact/5V9f8XzgxuMQdnzMuSEzzm), its lock-choice.png was run 50467219329's.」
locked lock-choice seen/lock-choice.png
# 「[Opus 5.5] And Text (https://claude.ai/artifact/99JgqcjhWHfVd7CfVnH8t2):」
# 「[Opus 5.5] expanded of run 50342619399.」
locked lock-text seen/lock-text.png
# 「[Opus 5.6] differs is 1 for a picture that differs and for an alert not told, each said above.」
test "$differs" -eq 0
