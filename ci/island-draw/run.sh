#!/usr/bin/env bash
# The Choice's lock screen alone, asleep and lit: a proof, never merged.
set -euxo pipefail
xcodegen generate
mkdir -p seen
xcodebuild test -project IslandDraw.xcodeproj -scheme IslandDraw -sdk iphonesimulator -destination "id=$UDID" \
  -only-testing:IslandDrawLock/Lock/testTheChoiceIsDrawnLocked \
  -derivedDataPath dd-test ENABLE_DEBUG_DYLIB=NO > seen/choice.txt 2>&1 || { tail -60 seen/choice.txt; exit 1; }
cp /tmp/island-locked/*.png seen/
