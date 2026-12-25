#!/usr/bin/env bash
# 「[Opus 5.6] What draw.sh draws, drawn in the iPhone Simulator booted as $UDID, for a Mac draw.sh cannot run on:」
# 「[Opus 5.6] GitHub's ends it with a trap (run of 160167877264). The Home Screen widget is drawn here as well. The」
# 「[Opus 5.6] pictures are left in seen/. Nothing is compared: ci/island-draw holds the island to the pixel.」
set -euo pipefail
cd "$(dirname "$0")"
root=$(git rev-parse --show-toplevel)
sdk=$(xcrun --sdk iphonesimulator --show-sdk-path)
flags=(-swift-version 5 -sdk "$sdk" -target arm64-apple-ios17.2-simulator)
run=$(mktemp -d)
trap 'rm -rf "$run"' EXIT
pinned=$(python3 -I -c 'import sys; print(next(l.split()[1] for l in open(sys.argv[1]) if l.strip().startswith("revision:")))' ../island-draw/project.yml)
git -C "$run" init -q source
git -C "$run/source" fetch -q --depth 1 https://github.com/teranos/sacred-error "$pinned"
git -C "$run/source" checkout -q FETCH_HEAD
xcrun swiftc "${flags[@]}" -emit-module -emit-library -static -parse-as-library -module-name SacredError \
  -emit-module-path "$run/SacredError.swiftmodule" -o "$run/libSacredError.a" "$run"/source/Sources/SacredError/*.swift
xcrun swiftc "${flags[@]}" -emit-module -emit-library -static -parse-as-library -module-name SacredErrorReport -I "$run" \
  -emit-module-path "$run/SacredErrorReport.swiftmodule" -o "$run/libSacredErrorReport.a" Report.swift
app="$run/Fast.app"
mkdir -p "$run/swift" "$app"
python3 -I sources.py "$root/island" "$run/swift"
cp Info.plist "$app/Info.plist"
xcrun swiftc "${flags[@]}" -D ISLAND_USAGE -Onone -suppress-warnings -parse-as-library -module-name Fast -I "$run" -L "$run" \
  -lSacredError -lSacredErrorReport "$run"/swift/*.swift ../island-draw/App/Cases.swift StandIn.swift Draw.swift -o "$app/fast"
codesign -s - -f "$app"
rm -rf seen && mkdir seen
xcrun simctl install "$UDID" "$app"
xcrun simctl launch --console-pty "$UDID" nl.sbvh.islandfast "$PWD/seen" "$PWD/../island-draw/App/shade-start.json" || echo "the launch ended with $?"
ls seen
if [ ! -f seen/home-lasts-medium-smallest.png ]; then
  # 「[Opus 5.6] The system writes why an app ended a moment after it did.」
  sleep 20
  find "$HOME/Library/Logs/DiagnosticReports" -name 'fast*.ips' -exec cat {} +
  xcrun simctl spawn "$UDID" log show --last 3m --style compact --predicate 'process == "fast"' | tail -60
  exit 1
fi
test -f seen/home-lasts-medium-smallest.png
