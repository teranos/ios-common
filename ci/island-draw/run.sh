#!/usr/bin/env bash
# Slot 1 alone, drawn as if the system hides: to be seen, never merged.
set -euxo pipefail
xcodegen generate
mkdir -p seen
xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -only-testing:IslandDrawLock/Lock/testTheChoiceIsDrawnLocked -only-testing:IslandDrawLock/Lock/testTheTextIsDrawnLocked \
  -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > seen/one.txt 2>&1 || { tail -60 seen/one.txt; exit 1; }
cp /tmp/island-locked/*.png seen/
