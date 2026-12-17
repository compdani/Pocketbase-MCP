# PocketBaseMCPChat

Native Swift 6 client and SwiftUI chat interface for the PocketBase MCP chat HTTP API (protocol v1), mirroring [`@pocketbase-mcp/chat-client`](../client/README.md) and `agent-panel`'s `<agent-page>`.

## Products

- **`PBMCPChat`** (Foundation only, no SwiftUI dependency):
  - `ChatClient` — `URLSession` async/await transport with per-request `getToken` (`Authorization` header only), `Idempotency-Key` support, multipart attachment upload, and `URLSession.bytes` SSE streaming.
  - `SSEParser` — incremental, UTF-8 byte-safe Server-Sent Events parser handling LF/CRLF/CR line endings, heartbeats, persistent `id`, and UTF-8 `maxEventBytes` limits.
  - `ChatReducer` — pure value-type port of `chat/reducer.go` and `reducer.mjs` with replay deduplication, gap detection, and strict proposal validation.
  - `ChatController` — `@MainActor @Observable` controller with list sync, reconnect + idle backoff, `resync_required` reload & polling, proposals + editor adapter, attachment validation & uploads, catalog choices & reasoning effort, context window & compaction, per-turn page context, and account switching.
  - Pure presentation helpers (`entriesFromState`, `proposalEntryOf`, `errorCode`, `errorText`, `proposalErrorText`, `modelsFromState`, `effortOptionFromState`, `contextUsageFromState`).
- **`PBMCPChatUI`** (SwiftUI + `MarkdownUI`):
  - `ChatPage` — `NavigationSplitView`-friendly full-page view binding a `ChatController` with a conversation sidebar, inline title rename, streaming transcript, collapsible tool rows with JSON details, proposal cards (Approve/Reject, state badges, warnings, conflict/refusal notices), usage readout, error banner, `transcriptEnd` slot, and empty state.
  - `ChatPanel` — compact dockable or `floating` side-panel view (equivalent of `<agent-panel>` v0.4.1 / v0.5.1) with a header conversation-switcher popover (`conversationsMenu`), New chat & Close controls, `headerStart` / `headerActions` / `switcherEnd` / `transcriptEnd` slots, and optional empty-state `suggestions`.
  - `ComposerView` — multi-line composer with `⌘↩` send, file picker, drag-and-drop & paste attachments, mention trigger, grouped model menu & reasoning effort picker, context ring + Compact popover, cancel while streaming, and `disabled` state.
  - `SafeMarkdownView` / `SafeMarkdownSanitizer` — renders GFM tables, code blocks, and line breaks via `MarkdownUI`; raw HTML in model output is shown as literal text and links only open for `http`, `https`, `mailto`, and `#`.

- **PBMCPChatOpenUI** — [native OpenUI responses](#native-openui) with a customizable component library.

## Usage

```swift
import PBMCPChat
import PBMCPChatUI
import SwiftUI

let client = ChatClient(
    baseURL: URL(string: "https://example.com")!,
    getToken: { try await auth.validToken() }
)

let controller = try ChatController(
    client: client,
    storageKey: ChatAccountKey(
        appUrl: "https://example.com",
        mount: "/",
        authCollectionId: "users",
        userId: currentUser.id
    ),
    context: { ["app": .string("my-app"), "screen": .string("assistant")] }
)

struct AssistantView: View {
    let controller: ChatController

    var body: some View {
        ChatPage(
            controller: controller,
            placeholder: "Ask anything…",
            emptyTitle: "How can I help?",
            emptyText: "Every change the assistant suggests waits for your approval.",
            renamable: true,
            onLinkTap: { url in NSWorkspace.shared.open(url) }
        ) {
            // Optional transcriptEnd slot
        }
        .task {
            await controller.initialize()
        }
    }
}

// Compact / floating side-panel (equivalent of <agent-panel conversations-menu floating closable>):
struct SidePanelView: View {
    let controller: ChatController
    let onClose: () -> Void
    let onOpenFullPage: () -> Void

    var body: some View {
        ChatPanel(
            controller: controller,
            heading: "Assistant",
            suggestions: ["Summarize today's tasks", "Draft a status update"],
            conversationsMenu: true,
            floating: true,
            onClose: onClose,
            headerStart: { Image(systemName: "sparkles").foregroundStyle(.secondary) },
            headerActions: { EmptyView() },
            switcherEnd: { Button("Open in full page", action: onOpenFullPage) },
            transcriptEnd: { EmptyView() }
        )
    }
}
```

## Guarantees

Matches `@pocketbase-mcp/chat-client`:

- **No token in URLs.** `getToken()` runs before every request and is sent only in the `Authorization` header.
- **Idempotent send.** Network failures before a response retry up to three times with the same `Idempotency-Key`.
- **Reconnect without replaying turns.** Streams reconnect from `lastSeq` with idle timeout and exponential backoff.
- **Resync is explicit.** A 409 `resync_required` or reducer gap reloads canonical state and polls until terminal.
- **Account switch clears state.** Account keys are percent-encoded per field; switching aborts in-flight work, clears state synchronously, and ignores late responses.
- **Nothing is persisted.** Server history is canonical.
- **No implied saves.** A proposal, approval, or editor outcome is never presented as a saved write.

## Tests

```sh
swift test --package-path frontend/swift
```

Conformance fixtures are shared with the JS client (`frontend/client/test/fixtures/` and `frontend/swift/Tests/PBMCPChatTests/Fixtures/`).

## Native OpenUI

Add the **PBMCPChatOpenUI** product alongside PBMCPChatUI. It uses Swift Charts
and the [OpenUI Swift SDK](https://www.openui.com/docs/api-reference/swift-lang).
The SDK requires Swift 6.4 (Xcode 27+) and Xcode may ask you to trust
OpenUIMacros. Earlier compilers still get the original products.

```swift
import PBMCPChat
import PBMCPChatUI
import PBMCPChatOpenUI
import SwiftUI

struct Assistant: View {
    let controller: ChatController

    var body: some View {
        ChatPage(controller: controller) { EmptyView() }
            .chatOpenUI()
    }
}
```

Use the same modifier on ChatPanel. Only assistant messages beginning with
`root = Stack(...)` or another component are recognized. A single openui or
openui-lang fence also works. Ordinary replies retain the Markdown renderer.
SSE responses render progressively. History reloads from the original text.
Local form edits are lost when a row unmounts.

The default library shares 83 names and positional argument lists with the
Vue example, including KPI. Compose dashboards with Stack, Card, Table and
charts. Forms use native pickers, text inputs, toggles, sliders, selection
controls and SDK validation. Card grids, carousels, tabs, lists, galleries
and modals use platform layouts. Some visual options are approximate,
including icon mapping, sizing and chart styling. Image views load HTTPS
URLs. Use trusted image sources. Password entry is disabled.

Try `openui dashboard`, `openui charts`, `openui cards` and `openui form`
against the stock offline provider. For real providers use the browser
example's shared catalog or export the Swift spec. From the
monorepo root with the Vue example dependencies installed:

```sh
swift run --package-path frontend/swift ChatOpenUISpec > /tmp/chat-openui.json
export MCP_CHAT_OPENUI_SPEC=/tmp/chat-openui.json
OPENUI_SWIFT_SPEC=/tmp/chat-openui.json node --test examples/chat/vue/openui.test.mjs
```

The stock and fork examples load the catalog at startup with backend v0.3.3 or later. Remove the old
OpenUI text from MCP_CHAT_SYSTEM. In a host app, use chat.LoadOpenUI
and set RunnerConfig.OpenUI or TurnSetup.OpenUI for compatible clients.
The runner offers find_ui to load signatures on demand. For a model without
tools use `node examples/chat/vue/prompt.mjs /tmp/chat-openui.json` as a
standalone system prompt instead. For the SDK's alternative Col-rooted catalog use
`.chatOpenUI(library: ChatOpenUI.intelligent)` and generate the prompt
from that library's spec.

### Link to records in the app

Automatic source citation guidance requires backend v0.3.4 or later.
Use the source link catalog with your app’s router. Export the matching
spec with `swift run --package-path frontend/swift ChatOpenUISpec --source-links`.

```swift
ChatPage(controller: controller) { EmptyView() }
    .chatOpenUI(library: ChatOpenUI.withSourceLinks)
    .chatSourceLinks(basePath: "/admin") { path in
        router.push(path)
    }
```

For `root = Stack([SourceLink("View campaign", "/admin/campaigns/abc")])`
the router receives the normalized path on tap. Query strings and fragments
are preserved. Paths outside the configured subtree, including traversal
after normalization, render as text. Without a navigator all labels remain
plain text. The host controls route authorization and redirects. To add
more components, extend `ChatOpenUI.withSourceLinks` and export its updated spec.

Use `/` or a prefix such as `/admin/team` with no trailing slash. Each
segment accepts ASCII letters, digits, underscores, hyphens and tildes.
The navigator receives the full path. Strip the prefix once if your router
already supplies it. Hash routers must validate the fragment separately.
The Vue parity check above uses the default spec without `--source-links`.

### Register your own views

For a custom view that sends a chat action, read
`@Environment(\.chatActionsDisabled) private var actionsDisabled` and apply
`.disabled(actionsDisabled)` to its submit button. The chat ignores submissions
while another reply is running or the composer is disabled. Local navigation
can remain active in completed replies. The streaming reply itself is disabled.
Libraries without SourceLink, including `ChatOpenUI.intelligent`, disable
the entire response while busy. In SourceLink libraries, custom action
buttons should use the environment key so navigation stays available.

```swift
import PBMCPChatOpenUI
import SwiftUI

/// Display a fulfillment status inside a Stack.
@OpenUIComponent
struct StatusBadge: View {
    var status: String
    var body: some View {
        Text(status).font(.caption.bold()).padding(6)
            .background(.tint.opacity(0.12), in: Capsule())
    }
}

let appLibrary = ChatOpenUI.library.extend(components: [StatusBadge.self])
```

Apply `.chatOpenUI(library: appLibrary)`. In a build tool that imports
your components, write `appLibrary.specJSON` to a file and pass it to the
same prompt generator. Regenerate when props change. For example,
`root = Stack([StatusBadge("Ready")])` renders the badge. Use the throwing
`validatedExtend` API for dynamically assembled libraries. Register matching
components in browser clients sharing the transcript.

### Handle actions

By default @ToAssistant opens a review sheet. Sending includes the message,
action context and only the named form's fields. Values enter normal chat
history. The submission preserves composer text and pending attachments.
It cannot approve a proposal. The adapter installs no tool provider and
ignores URL and custom action events by default.

An optional `.chatOpenUI(library: appLibrary) { event, send in ... }`
handler replaces the review flow. Validate the event, review the message
with the user, then call `send(text)`. The callback targets the originating
conversation and account. Custom actions and functions can also be
registered through the SDK library extension API.
