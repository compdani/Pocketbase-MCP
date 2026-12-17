import Foundation
import OpenUI
import SwiftUI

extension ChatOpenUI {
    /// Export this library's spec for hosts that install chatSourceLinks.
    public static let withSourceLinks = library.extend(components: [SourceLink.self])

    static func validSourceBase(_ base: String) -> Bool {
        base.wholeMatch(of: #/\/(?:[a-zA-Z0-9_~-]+(?:\/[a-zA-Z0-9_~-]+)*)?/#.matchingSemantics(.unicodeScalar)) != nil
    }

    public static func sourceLinkPath(_ href: String, basePath: String = "/admin") -> String? {
        let value = href.trimmingCharacters(in: .whitespacesAndNewlines)
        let scalars = value.unicodeScalars
        guard validSourceBase(basePath),
              !scalars.contains(where: { $0.properties.isWhitespace || $0.value < 32 || $0.value == 127 || $0 == "\\" }),
              value.firstMatch(of: #/%(?![a-fA-F0-9]{2})/#.matchingSemantics(.unicodeScalar)) == nil else { return nil }

        // Encode each component separately. Foundation's automatic repair can
        // double-encode existing escapes when another scalar needs escaping.
        let fragment = scalars.firstIndex(of: "#") ?? scalars.endIndex
        let query = scalars[..<fragment].firstIndex(of: "?") ?? fragment
        let raw = String(scalars[..<query])
        func within(_ path: String) -> Bool {
            path == basePath || path.hasPrefix(basePath == "/" ? "/" : basePath + "/")
        }
        let forbidden = #/%(?:2[fF]|5[cC]|25|0[0-9a-fA-F]|1[0-9a-fA-F]|7[fF])/#.matchingSemantics(.unicodeScalar)
        let percent = CharacterSet(charactersIn: "%")
        guard within(raw), !raw.hasPrefix("//"), raw.firstMatch(of: forbidden) == nil,
              let encoded = raw.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed.union(percent)),
              let parts = URLComponents(string: encoded, encodingInvalidCharacters: false),
              parts.host == nil, parts.scheme == nil, parts.percentEncodedPath.firstMatch(of: forbidden) == nil,
              let search = String(scalars[query..<fragment]).addingPercentEncoding(
                withAllowedCharacters: .urlQueryAllowed.union(CharacterSet(charactersIn: "%[]"))),
              let hash = String(scalars[fragment...]).addingPercentEncoding(
                withAllowedCharacters: .urlFragmentAllowed.union(CharacterSet(charactersIn: "%[]#"))) else { return nil }

        // Resolve encoded dots too. Foundation and web routers differ on these.
        var segments = [String]()
        let input = parts.percentEncodedPath.dropFirst().split(separator: "/", omittingEmptySubsequences: false)
        for (index, segment) in input.enumerated() {
            let dot = segment.lowercased().replacingOccurrences(of: "%2e", with: ".")
            if dot == "." || dot == ".." {
                if dot == ".." { _ = segments.popLast() }
                if index == input.count - 1 { segments.append("") }
            } else {
                segments.append(String(segment))
            }
        }
        let path = "/" + segments.joined(separator: "/")
        guard within(path), !path.hasPrefix("//") else { return nil }
        return path + search + hash
    }
}

struct SourceRoute: Sendable {
    let basePath: String
    let navigate: @MainActor @Sendable (String) -> Void

    @MainActor static func action(for href: String, route: SourceRoute?, enabled: Bool) -> (() -> Void)? {
        guard enabled, let route, let path = ChatOpenUI.sourceLinkPath(href, basePath: route.basePath) else { return nil }
        return { route.navigate(path) }
    }
}

private extension EnvironmentValues {
    @Entry var sourceRoute: SourceRoute?
}

extension View {
    public func chatSourceLinks(basePath: String = "/admin",
                                navigate: @escaping @MainActor @Sendable (String) -> Void) -> some View {
        assert(ChatOpenUI.validSourceBase(basePath), "Invalid SourceLink basePath")
        return environment(\.sourceRoute, SourceRoute(basePath: basePath, navigate: navigate))
    }
}

@OpenUIComponent struct SourceLink: View {
    var label: String
    var href: String
    var body: some View { SourceControl(label: label, href: href) }
}

private struct SourceControl: View {
    @Environment(\.sourceRoute) private var route
    @Environment(\.isEnabled) private var enabled
    let label: String
    let href: String

    var body: some View {
        if let action = SourceRoute.action(for: href, route: route, enabled: enabled) {
            Button(action: action) { Text(verbatim: label) }
                .buttonStyle(.borderless).accessibilityAddTraits(.isLink)
        } else {
            Text(verbatim: label)
        }
    }
}
