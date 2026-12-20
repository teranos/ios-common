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
}
