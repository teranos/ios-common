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
      # 「[Opus 5.5] An iOS can come as more than one runtime (the image's iPhone Duo has one of its own): the one that」
      # 「[Opus 5.5] holds the named iPhone.」
      RUNTIMES=$(xcrun simctl list runtimes available -j | jq -c --arg v "${version}" '[.runtimes[] | select(.platform == "iOS" and .version == $v) | .identifier]')
      [ "$RUNTIMES" != "[]" ] || { echo "this Xcode carries no iOS ${version} Simulator"; xcrun simctl list runtimes; exit 1; }
      FOUND=$(xcrun simctl list devices available -j | jq -r --argjson rts "$RUNTIMES" --arg phone "${iphone}" '[.devices | to_entries[] | select(.key as $k | $rts | index($k)) | .key as $rt | .value[] | select(.name == $phone) | "\($rt) \(.udid)"] | first // empty')
      [ -n "$FOUND" ] || { echo "no iOS ${version} runtime has an ${iphone}"; xcrun simctl list devices available; exit 1; }
      RUNTIME=''${FOUND% *}
      UDID=''${FOUND#* }
      echo "UDID=$UDID" >> "$GITHUB_ENV"
      echo "runtime: $RUNTIME, ${iphone}: $UDID"
      xcrun simctl boot "$UDID"
      xcrun simctl bootstatus "$UDID" -b
    '';
  };
}
