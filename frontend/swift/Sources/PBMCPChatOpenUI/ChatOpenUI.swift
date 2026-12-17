@_exported import OpenUI
import OpenUIIntelligentUI
import PBMCPChatUI
import SwiftUI

public enum ChatOpenUI {
    /// Alternative SDK catalog for hosts generating Col-rooted Intelligent UI.
    public static let intelligent = IntelligentUI.library

    /// Stack-rooted library for shared browser and native chat programs.
    public static let library = OpenUILibrary(root: Stack.self, components: [
        Icon.self, IconButton.self, Tag.self, PlainText.self,
        BoldText.self, IconText.self, ImageText.self, ImageTextLarge.self,
        MetricIndicatorInline.self, MetricIndicatorWithStrikethrough.self, SnippetCardItem.self, OverviewCardItem.self,
        ContextCardItem.self, VisualCardItem.self, CompositeCardItem.self, VisualCardBlock.self,
        SnippetCardBlock.self, OverviewCardBlock.self, ContextCardBlock.self, CompositeCardBlock.self,
        FieldLabel.self, MarkDownRenderer.self, InlineHeader.self, CodeBlock.self, TextCallout.self,
        Callout.self, ImageBlock.self, ImageGallery.self, StepsItem.self, Steps.self,
        EntityList.self, ListItem.self, ListBlock.self, Modal.self, SwitchItem.self,
        SwitchGroup.self, OptionCard.self, OptionCards.self, EditableTable.self,
        Stack.self, Card.self, CardHeader.self, TextContent.self, KPI.self, TagBlock.self,
        Separator.self, Carousel.self, ChatImage.self, DataTable.self, Col.self,
        Tabs.self, TabItem.self, Accordion.self, AccordionItem.self,
        BarChart.self, LineChart.self, AreaChart.self, HorizontalBarChart.self, Series.self, PieChart.self,
        RadarChart.self, RadialChart.self, ScatterChart.self, ScatterSeries.self, Point.self, Slice.self, SingleStackedBarChart.self,
        ChatForm.self, FormControl.self, Buttons.self, ChatButton.self, Input.self, TextArea.self,
        Select.self, SelectItem.self, Chips.self, ChipItem.self, DateField.self, SliderField.self,
        CheckBoxGroup.self, CheckBoxItem.self, RadioGroup.self, RadioItem.self
    ])

    static func responseDisabled(_ library: OpenUILibrary, streaming: Bool, busy: Bool) -> Bool {
        streaming || (busy && !library.componentNames.contains("SourceLink"))
    }

    static func program(_ content: String) -> String? {
        var text = content.trimmingCharacters(in: .whitespacesAndNewlines)
        if let newline = text.firstIndex(of: "\n"),
           ["```openui", "```openui-lang"].contains(text[..<newline].lowercased()) {
            text = String(text[text.index(after: newline)...])
            if text.hasSuffix("\n```") { text.removeLast(4) }
        }
        return text.range(of: #"^root\s*=\s*[A-Z]\w*\s*\("#, options: .regularExpression) == nil ? nil : text
    }

    static func message(_ event: OpenUIActionEvent) -> String? {
        guard case .continueConversation(let label, _, _) = event else { return nil }
        return message(label, params: event.params, formName: event.formName, state: event.formState)
    }

    static func message(_ label: String, params: OpenUIValue, formName: String?, state: OpenUIState?) -> String {
        var parts = [label]
        if params.jsonString != "{}" { parts.append(params.jsonString) }
        // Never forward other forms or page-level variables from this message.
        if let name = formName, let raw = state?[name],
           let fields = try? OpenUIState(json: raw.jsonString) {
            let values = fields.keys.map { key in
                (key, fields[key]?[key: "value"] ?? fields[key] ?? .null)
            }
            parts.append(OpenUIState([name: .record(values)]).json)
        }
        return parts.joined(separator: "\n")
    }
}

extension View {
    /// Install on ChatPage or ChatPanel. A custom action handler replaces the
    /// built-in review sheet and receives a conversation-scoped send closure.
    public func chatOpenUI(
        library: OpenUILibrary = ChatOpenUI.library,
        onAction: (@MainActor @Sendable (OpenUIActionEvent, @escaping @MainActor (String) -> Void) -> Void)? = nil
    ) -> some View {
        environment(\.chatAssistantRenderer) { entry, model in
            guard let source = ChatOpenUI.program(entry.content),
                  let id = model.state.activeConversationId else { return nil }
            return AnyView(ChatResponse(source: source, streaming: entry.isStreaming,
                conversation: id, account: model.controller.accountKey, model: model, library: library, action: onAction)
                .id([model.controller.accountKey, id, entry.id]))
        }
    }
}

extension EnvironmentValues {
    /// Disable controls that send chat actions while the composer is unavailable.
    /// Navigation and other local controls can remain available in completed replies.
    @Entry public var chatActionsDisabled = false
}

private struct ChatResponse: View {
    let source: String
    let streaming: Bool
    let conversation: String
    let account: String?
    let model: ChatPageViewModel
    let library: OpenUILibrary
    let action: (@MainActor @Sendable (OpenUIActionEvent, @escaping @MainActor (String) -> Void) -> Void)?
    @State private var review: String?
    @State private var invalid = false
    @State private var state = OpenUIState([:])

    private func send(_ text: String) {
        Task {
            guard account == model.controller.accountKey else { return }
            await model.submitResponse(text, conversationID: conversation)
        }
    }

    var body: some View {
        let busy = model.isRunning || model.isComposerDisabled
        VStack(alignment: .leading) {
            OpenUIView(source, isStreaming: streaming, state: $state)
                .openUILibrary(library)
                .onOpenUIError { invalid = !$0.isEmpty }
                .onOpenUIAction { event in
                    guard !streaming, !model.isRunning, !model.isComposerDisabled else { return }
                    if let action { action(event, send) }
                    else { review = ChatOpenUI.message(event) }
                }
                .environment(\.chatActionsDisabled, busy)
                .disabled(ChatOpenUI.responseDisabled(library, streaming: streaming, busy: busy))
            if invalid && !streaming {
                DisclosureGroup("Some content could not be displayed. View source") {
                    Text(verbatim: source).font(.body.monospaced()).textSelection(.enabled)
                }
            }
        }
        .sheet(isPresented: Binding(get: { review != nil }, set: { if !$0 { review = nil } })) {
            VStack(alignment: .leading, spacing: 16) {
                Text("Send to chat?").font(.headline)
                ScrollView { Text(verbatim: review ?? "").textSelection(.enabled) }
                HStack {
                    Button("Cancel", role: .cancel) { review = nil }
                    Spacer()
                    Button("Send") {
                        if let review { send(review) }
                        review = nil
                    }.buttonStyle(.borderedProminent).disabled(model.isRunning || model.isComposerDisabled)
                }
            }.padding().frame(minWidth: 280, minHeight: 240)
        }
    }
}
