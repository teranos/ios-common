# 「[Opus 5.5] The one Xcode the island is built with: by the app that ships it (ci/ios.nix)」
# 「[Opus 5.5] and by every job that tests or draws it in the Simulator.」
#
# 「[Opus 5.5] ITMS-90725: from April 2027 an upload is built with the iOS 27 SDK, which」
# 「[Opus 5.5] Xcode 27 carries. GitHub's xcode-27 image holds it (actions/runner-images」
# 「[Opus 5.5] images/macos/xcode-27-arm64-Readme.md).」
rec {
  version = "27.2";
  image = "xcode-27";
  step = {
    name = "Xcode ${version}";
    run = ''
      sudo xcode-select -s /Applications/Xcode_${version}.app
      xcodebuild -version
      xcrun --sdk iphoneos --show-sdk-version
    '';
  };
  # 「[Opus 5.5] The iPhone the island is tested and drawn on, under the iOS this Xcode carries. ci/island-draw/agreed」
  # 「[Opus 5.5] was drawn on an iPhone 17 Pro under iOS 26.2; the xcode-27 image carries no 17 Pro, and its Pro is」
  # 「[Opus 5.5] this one. The image's iPhone Duo has two displays, and a screenshot of it chooses none.」
  iphone = "iPhone 18 Pro";
  boot = {
    name = "Boot the ${iphone}";
    run = ''
      RUNTIME=$(xcrun simctl list runtimes available -j | jq -r --arg v "${version}" '[.runtimes[] | select(.platform == "iOS" and .version == $v)] | first | .identifier // empty')
      [ -n "$RUNTIME" ] || { echo "this Xcode carries no iOS ${version} Simulator"; xcrun simctl list runtimes; exit 1; }
      UDID=$(xcrun simctl list devices available -j | jq -r --arg rt "$RUNTIME" --arg phone "${iphone}" '[.devices[$rt][] | select(.name == $phone)] | first | .udid // empty')
      [ -n "$UDID" ] || { echo "$RUNTIME has no ${iphone}"; xcrun simctl list devices available; exit 1; }
      echo "UDID=$UDID" >> "$GITHUB_ENV"
      echo "runtime: $RUNTIME, ${iphone}: $UDID"
      xcrun simctl boot "$UDID"
      xcrun simctl bootstatus "$UDID" -b
    '';
  };
}
