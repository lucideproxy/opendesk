// swift-tools-version: 6.2

import PackageDescription

let package = Package(
  name: "OpenDeskKit",
  platforms: [.iOS(.v26), .macOS(.v15)],
  products: [
    .library(name: "OpenDeskKit", targets: ["OpenDeskKit"]),
    .library(name: "OpenDeskRTC", targets: ["OpenDeskRTC"]),
  ],
  dependencies: [
    .package(url: "https://github.com/stasel/WebRTC.git", exact: "159.0.0")
  ],
  targets: [
    .target(name: "OpenDeskKit"),
    .target(
      name: "OpenDeskRTC",
      dependencies: ["OpenDeskKit", .product(name: "WebRTC", package: "WebRTC")]
    ),
    .testTarget(name: "OpenDeskKitTests", dependencies: ["OpenDeskKit"]),
    .testTarget(name: "OpenDeskLiveTests", dependencies: ["OpenDeskKit", "OpenDeskRTC"]),
  ]
)
