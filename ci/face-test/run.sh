#!/usr/bin/env bash
# 「[Opus 5.6] Each of the three presses in a run of its own, filmed, with what the app logged beside it. $UDID is a booted iPhone.」
set -uxo pipefail
xcodegen generate
mkdir -p seen
xcodebuild build-for-testing -project FaceTest.xcodeproj -scheme FaceTest -configuration Debug -sdk iphonesimulator \
  -destination "id=$UDID" -derivedDataPath dd ENABLE_DEBUG_DYLIB=NO > seen/build.txt 2>&1 || { tail -60 seen/build.txt; exit 1; }
for one in Here Signs Front; do
  xcrun simctl io "$UDID" recordVideo --codec=h264 --force "seen/$one.mp4" > /dev/null 2>&1 &
  FILM=$!
  xcodebuild test-without-building -project FaceTest.xcodeproj -scheme FaceTest -sdk iphonesimulator \
    -destination "id=$UDID" -derivedDataPath dd -only-testing:"Press/Press/test$one" > "seen/$one.txt" 2>&1
  echo "$one: the test ended $?"
  kill -INT "$FILM"; wait "$FILM"
  xcrun simctl spawn "$UDID" log show --last 4m --style compact --predicate 'subsystem == "nl.sbvh.facetest"' > "seen/$one.log"
  xcrun simctl spawn "$UDID" log show --last 4m --style compact \
    --predicate 'subsystem == "com.apple.LocalAuthentication" OR process == "coreauthd"' > "seen/$one-auth.log"
  grep -F "FACE" "seen/$one.txt" "seen/$one.log" || tail -40 "seen/$one.txt"
done
cp /tmp/face-seen/*.png seen/
