#!/usr/bin/env bash
# 「[Opus 5.6] The open approval on $UDID, with iOS's own edge and with ours, in light and in dark.」
set -uxo pipefail
xcodegen generate
mkdir -p seen
xcodebuild build-for-testing -project FaceTest.xcodeproj -scheme FaceTest -configuration Debug -sdk iphonesimulator \
  -destination "id=$UDID" -derivedDataPath dd ENABLE_DEBUG_DYLIB=NO > seen/build.txt 2>&1 || { tail -60 seen/build.txt; exit 1; }
for look in light dark; do
  xcrun simctl ui "$UDID" appearance "$look"
  for one in Plain Rim; do
    rm -rf /tmp/face-seen
    xcodebuild test-without-building -project FaceTest.xcodeproj -scheme FaceTest -sdk iphonesimulator \
      -destination "id=$UDID" -derivedDataPath dd -only-testing:"Press/Drawn/test$one" > "seen/$look-$one.txt" 2>&1
    echo "$look $one: the test ended $?"
    for picture in /tmp/face-seen/*.png; do cp "$picture" "seen/$look-$(basename "$picture")"; done
    xcrun simctl spawn "$UDID" log show --last 2m --style compact --predicate 'subsystem == "nl.sbvh.facetest"' > "seen/$look-$one.log"
    xcrun simctl terminate "$UDID" nl.sbvh.facetest.app; xcrun simctl uninstall "$UDID" nl.sbvh.facetest.app; sleep 3
    grep -h -F "DRAWN" "seen/$look-$one.txt" "seen/$look-$one.log" | sort -u | tail -12
  done
done
[ "$PHONE" = "iPhone 18 Pro" ] || exit 0
swiftc -O measure.swift -o dd/measure
for picture in light-plain dark-plain dark-rim light-rim; do
  dd/measure agreed/approval.png "seen/$picture.png" 1122 97
  FIT=$?
done
exit $FIT
