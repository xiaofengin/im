// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "IMKit",
    platforms: [
        .iOS(.v15), // Xcode 27 支持的最低模拟器部署目标为 15.0（源码接口仍避免使用 iOS 15 专属 API）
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
