// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "IMKit",
    platforms: [
        .iOS(.v13),
    ],
    products: [
        .library(name: "IMKit", targets: ["IMKit"]),
    ],
    targets: [
        .binaryTarget(
            name: "IMCore",
            path: "Frameworks/IMCore.xcframework"
        ),
        .target(
            name: "IMKit",
            dependencies: ["IMCore"]
        ),
        .testTarget(
            name: "IMKitTests",
            dependencies: ["IMKit"]
        ),
    ]
)
