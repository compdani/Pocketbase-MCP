import Foundation
import OpenUILang
import SwiftUI
import Testing
@testable import PBMCPChatOpenUI

@OpenUIComponent struct StatusBadge: View {
    var status: String
    var body: some View { Text(status) }
}

@Suite("Native OpenUI")
@MainActor
struct LibraryTests {
    @Test func customComponent() throws {
        let base = ChatOpenUI.library
        let custom = try base.validatedExtend(components: [StatusBadge.self])
        #expect(!base.componentNames.contains("StatusBadge"))
        let parser = try OpenUILang.Library(json: LangText(custom.specJSON))
        let result = parser.parse(#"root = Stack([StatusBadge("Ready")])"#)
        #expect(result.root != nil)
        #expect(result.meta.errors.isEmpty)
        #expect(throws: OpenUILibraryError.self) { try custom.validatedExtend(components: [StatusBadge.self]) }
    }

    @Test func formScope() throws {
        let state = try OpenUIState(json: #"{"trip":{"city":{"value":"Porto"}},"other":{"secret":3},"$x":1}"#)
        let message = ChatOpenUI.message("Plan", params: .record([]), formName: "trip", state: state)
        #expect(message == "Plan\n" + #"{"trip":{"city":"Porto"}}"#)
        #expect(ChatOpenUI.message("Next", params: .record([]), formName: nil, state: state) == "Next")
    }

    @Test func detection() {
        #expect(ChatOpenUI.program("Plain Markdown") == nil)
        #expect(ChatOpenUI.program("Example\nroot = Stack([])") == nil)
        #expect(ChatOpenUI.program("```openui-lang\nroot = Stack([])\n```") == "root = Stack([])")
        #expect(ChatOpenUI.program("root = Stack([Card(") != nil)
    }

    @Test func sharedExamples() throws {
        let dir = URL(fileURLWithPath: #filePath).deletingLastPathComponent()
            .appendingPathComponent("../../../../examples/stock/openui").standardizedFileURL
        // The standalone Swift mirror has no Go example directory.
        guard FileManager.default.fileExists(atPath: dir.path) else { return }
        let parser = try OpenUILang.Library(json: LangText(ChatOpenUI.library.specJSON))
        for name in ["form", "charts", "cards", "dashboard"] {
            let text = try String(contentsOf: dir.appendingPathComponent(name + ".openui"), encoding: .utf8)
            var stream = parser.stream()
            for line in text.split(separator: "\n") { _ = stream.push(LangText(String(line) + "\n")) }
            let result = stream.finish()
            #expect(result.root != nil)
            #expect(result.meta.errors.isEmpty, "\(name): \(result.meta.errors)")
            #expect(result.meta.unresolved.isEmpty)
            #expect(!result.meta.incomplete)
            let view = OpenUIView(text, isStreaming: false).openUILibrary(ChatOpenUI.library).frame(width: 480)
            let renderer = ImageRenderer(content: view)
            #expect((renderer.cgImage?.height ?? 0) > 60, "Empty native layout: \(name)")
        }
    }
}

extension LibraryTests {
    @Test func responseAvailability() {
        #expect(ChatOpenUI.responseDisabled(ChatOpenUI.intelligent, streaming: false, busy: true))
        #expect(ChatOpenUI.responseDisabled(ChatOpenUI.library, streaming: false, busy: true))
        #expect(ChatOpenUI.responseDisabled(ChatOpenUI.withSourceLinks, streaming: true, busy: true))
        #expect(!ChatOpenUI.responseDisabled(ChatOpenUI.withSourceLinks, streaming: false, busy: true))
        #expect(!ChatOpenUI.responseDisabled(ChatOpenUI.library, streaming: false, busy: false))
    }

    @Test func sourceLinks() throws {
        #expect(!ChatOpenUI.library.componentNames.contains("SourceLink"))
        let parser = try OpenUILang.Library(json: LangText(ChatOpenUI.withSourceLinks.specJSON))
        let result = parser.parse(#"root = Stack([SourceLink("Campaign", "/admin/campaigns/abc")])"#)
        #expect(result.root != nil)
        #expect(result.meta.errors.isEmpty)
        struct Vector: Decodable {
            let href: String
            let base: String?
            let expected: String?
        }
        let url = URL(fileURLWithPath: #filePath).deletingLastPathComponent()
            .appendingPathComponent("../PBMCPChatTests/Fixtures/source-links.json")
        for vector in try JSONDecoder().decode([Vector].self, from: Data(contentsOf: url)) {
            #expect(ChatOpenUI.sourceLinkPath(vector.href, basePath: vector.base ?? "/admin") == vector.expected,
                    "Unexpected route for \(vector.href)")
        }
    }

    @Test func sourceNavigation() throws {
        var destination: String?
        let route = SourceRoute(basePath: "/admin") { destination = $0 }
        let path = "/admin/a/../b"
        #expect(SourceRoute.action(for: path, route: nil, enabled: true) == nil)
        #expect(SourceRoute.action(for: path, route: route, enabled: false) == nil)
        #expect(SourceRoute.action(for: "/api", route: route, enabled: true) == nil)
        let tap = try #require(SourceRoute.action(for: path, route: route, enabled: true))
        #expect(destination == nil)
        tap()
        #expect(destination == "/admin/b")
    }
}
