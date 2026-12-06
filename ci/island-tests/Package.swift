// swift-tools-version:5.9
// The island's own Swift, compiled and tested in the iPhone Simulator: the
// same files the app and its widget compile (island/shared, island/app),
// 「[Opus 5.5] linked here, with the same SacredError the build pins」
// (apple/ios-project.py). What the island asks of a real node is tested by
// the app whose node it is (QNTX-App's ci/island-tests).
//
//   xcodebuild test -scheme IslandTests -destination 'platform=iOS Simulator,name=<an iPhone>'
import PackageDescription

let package = Package(
    name: "IslandTests",
    platforms: [.iOS("17.2")],
    dependencies: [
        .package(url: "https://github.com/teranos/sacred-error", revision: "689bd13a03cfe781fd71238503af688e748b6112"),
    ],
    targets: [
        .target(
            name: "Island",
            dependencies: [
                .product(name: "SacredError", package: "sacred-error"),
                .product(name: "SacredErrorReport", package: "sacred-error"),
            ],
            path: "Sources",
            // Objective-C, which a Swift target does not hold: it only begins the hand-over at launch.
            exclude: ["app/WaitsBoot.m"]
        ),
        .testTarget(
            name: "IslandTests",
            dependencies: [
                "Island",
                .product(name: "SacredError", package: "sacred-error"),
            ],
            path: "Tests/IslandTests"
        ),
    ]
)
