import PBMCPChatOpenUI
import SwiftUI
import Testing

// Use a normal import to verify this key is available to host components.
@Test @MainActor func hostActionAvailability() {
    let key = \EnvironmentValues.chatActionsDisabled
    var values = EnvironmentValues()
    #expect(!values[keyPath: key])
    values[keyPath: key] = true
    #expect(values.chatActionsDisabled)
    #expect(values.isEnabled)
}
