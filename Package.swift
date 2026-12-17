// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "PocketBaseMCPChat",
    platforms: [
        .macOS("26.0"),
        .iOS("26.0"),
    ],
    products: [
        .library(
            name: "PBMCPChat",
            targets: ["PBMCPChat"]
        ),
        .library(
            name: "PBMCPChatUI",
            targets: ["PBMCPChatUI"]
        ),
    ],
    dependencies: [
        .package(url: "https://github.com/gonzalezreal/swift-markdown-ui", exact: "2.4.1"),
    ],
    targets: [
        .target(
            name: "PBMCPChat",
            dependencies: []
        ),
        .target(
            name: "PBMCPChatUI",
            dependencies: [
                "PBMCPChat",
                .product(name: "MarkdownUI", package: "swift-markdown-ui"),
            ]
        ),
        .testTarget(
            name: "PBMCPChatTests",
            dependencies: ["PBMCPChat"],
            resources: [
                .copy("Fixtures"),
            ]
        ),
        .testTarget(
            name: "PBMCPChatUITests",
            dependencies: ["PBMCPChat", "PBMCPChatUI"]
        ),
    ]
)

// OpenUI's component macros require Swift 6.4. Earlier toolchains can
// continue to resolve and build both original products.
#if compiler(>=6.4)
package.dependencies.append(.package(url: "https://github.com/thesysdev/openui", exact: "1.3.0"))
package.products.append(.library(name: "PBMCPChatOpenUI", targets: ["PBMCPChatOpenUI"]))
package.targets.append(.target(name: "PBMCPChatOpenUI", dependencies: [
    "PBMCPChatUI",
    .product(name: "OpenUI", package: "openui"),
    .product(name: "OpenUIIntelligentUI", package: "openui"),
]))
package.targets.append(.executableTarget(name: "ChatOpenUISpec", dependencies: ["PBMCPChatOpenUI"]))
package.targets.append(.testTarget(name: "PBMCPChatOpenUITests", dependencies: [
    "PBMCPChatOpenUI",
    .product(name: "OpenUILang", package: "openui"),
]))
#endif
