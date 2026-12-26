#!/usr/bin/env bash
# "the fast loop fox pixel matching?"
#
# 「[Opus 5.5] The island's slots drawn on this Mac, with no Simulator: ci/island-fast/draw.sh」
# 「[Opus 5.5] leaves a picture of each case in seen/, and says of each how much of it is the one」
# 「[Opus 5.5] agreed to (ci/island-draw/agreed), and how many pixels it moved since main.」
# 「[Opus 5.5] The slots are Axioma.swift's own. What the system draws around them, the island's」
# 「[Opus 5.5] shape, the lock screen and a press held, is ci/island-draw's to show.」
set -euo pipefail
cd "$(dirname "$0")"
root=$(git rev-parse --show-toplevel)
sdk=$(xcrun --sdk macosx --show-sdk-path)
ios="$sdk/System/iOSSupport"
arch=x86_64
[ "$(sysctl -n hw.optional.arm64 2>/dev/null || echo 0)" = 1 ] && arch=arm64
flags=(-swift-version 5 -sdk "$sdk" -target "$arch-apple-ios17.2-macabi"
  -Fsystem "$ios/System/Library/Frameworks" -I "$ios/usr/lib/swift" -L "$ios/usr/lib/swift")
mkdir -p .cache
run=$(mktemp -d "$PWD/.cache/run.XXXXXX")
trap 'rm -rf "$run"' EXIT

# 「[Opus 5.5] sacred-error at the revision ci/island-draw pins, built once.」
pinned=$(python3 -I -c 'import sys; print(next(l.split()[1] for l in open(sys.argv[1]) if l.strip().startswith("revision:")))' ../island-draw/project.yml)
lib=".cache/sacred-error-$pinned-$arch"
if [ ! -f "$lib/whole" ]; then
  rm -rf "$lib" && mkdir -p "$lib/source"
  git -C "$lib/source" init -q
  git -C "$lib/source" fetch -q --depth 1 https://github.com/teranos/sacred-error "$pinned"
  git -C "$lib/source" checkout -q FETCH_HEAD
  swiftc "${flags[@]}" -emit-module -emit-library -static -parse-as-library -module-name SacredError \
    -emit-module-path "$lib/SacredError.swiftmodule" -o "$lib/libSacredError.a" "$lib"/source/Sources/SacredError/*.swift
  swiftc "${flags[@]}" -emit-module -emit-library -static -parse-as-library -module-name SacredErrorReport -I "$lib" \
    -emit-module-path "$lib/SacredErrorReport.swiftmodule" -o "$lib/libSacredErrorReport.a" Report.swift
  touch "$lib/whole"
fi

[ -x .cache/compare ] && [ .cache/compare -nt compare.swift ] || swiftc -O compare.swift -o .cache/compare

# 「[Opus 5.5] draw <island/> <where>: the island at that path, drawn into that folder.」
draw() {
  local work app
  work=$(mktemp -d "$run/work.XXXXXX")
  # 「[Opus 5.5] In an app's PlugIns as the widget is, so a link finds the app's scheme.」
  app="$work/App.app/PlugIns/Fast.app/Contents"
  mkdir -p "$work/swift" "$app/MacOS" "$2"
  cp App.plist "$work/App.app/Info.plist"
  python3 -I sources.py "$1" "$work/swift"
  cp Info.plist "$app/Info.plist"
  swiftc "${flags[@]}" -Onone -suppress-warnings -parse-as-library -module-name Fast -I "$lib" -L "$lib" \
    -lSacredError -lSacredErrorReport "$work"/swift/*.swift ../island-draw/App/Cases.swift StandIn.swift Draw.swift \
    -o "$app/MacOS/fast"
  codesign -s - -f "$work/App.app/PlugIns/Fast.app" 2>/dev/null
  "$app/MacOS/fast" "$2" "$PWD/../island-draw/App/shade-start.json"
}

# 「[Opus 5.5] Main's, drawn once for each island main has had, with the cases as they are here.」
main=$(git merge-base HEAD origin/main)
key=$( (git rev-parse "$main:island"; cat ../island-draw/App/Cases.swift ../island-draw/App/shade-start.json ./*.swift sources.py draw.sh) | shasum -a 256 | cut -c1-16)
before=".cache/main-$key"
if [ ! -d "$before" ]; then
  git -C "$root" archive "$main" island | tar -x -C "$run"
  # 「[Opus 5.6] A case that names what main's island does not have cannot be drawn on it, and is said so. Only what was」
  # 「[Opus 5.6] drawn is kept.」
  if draw "$run/island" "$run/seen"; then
    mv "$run/seen" "$before"
  else
    echo "main's island does not draw these cases"
    before="$run/none"
    mkdir -p "$before"
  fi
fi

rm -rf seen
draw "$root/island" "$PWD/seen"
.cache/compare ../island-draw/agreed "$before" seen
swift ../island-draw/slots.swift 0 0 seen/expanded-*.png
