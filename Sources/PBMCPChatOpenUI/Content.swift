import OpenUI
import PBMCPChatUI
import SwiftUI

@OpenUIName("Label") @OpenUIComponent struct FieldLabel: View {
    var text: String
    var body: some View { Text(text).font(.headline) }
}

@OpenUIComponent struct MarkDownRenderer: View {
    var textMarkdown: String
    var variant: String?
    var body: some View { SafeMarkdownView(textMarkdown) }
}

@OpenUIComponent struct InlineHeader: View {
    var heading: String
    var description: String?
    var body: some View { CardHeader(title: heading, subtitle: description) }
}

@OpenUIComponent struct CodeBlock: View {
    var language: String
    var codeString: String
    var body: some View {
        VStack(alignment: .leading) {
            Text(language).font(.caption)
            ScrollView(.horizontal) { Text(verbatim: codeString).monospaced().textSelection(.enabled) }
        }.padding(10).background(.secondary.opacity(0.08), in: .rect(cornerRadius: 10))
    }
}

@OpenUIComponent struct TextCallout: View {
    var variant: String?
    var title: String?
    var description: String?
    var body: some View {
        let color: Color = ["error": .red, "danger": .red, "warning": .orange, "success": .green][variant ?? ""] ?? .blue
        CardHeader(title: title, subtitle: description).padding(12)
            .background(color.opacity(0.1), in: .rect(cornerRadius: 10))
    }
}

@OpenUIComponent struct Callout: View {
    var variant: String
    var title: String
    var description: String
    @OpenUIBinding var visible: Bool?
    var body: some View {
        if visible != false { TextCallout(variant: variant, title: title, description: description) }
    }
}

@OpenUIComponent struct ImageBlock: View {
    var src: String
    var alt: String?
    var body: some View { ChatImage(alt: alt ?? "", src: src) }
}

@OpenUIModel(.inline) struct Photo {
    var src: String
    var alt: String?
    var details: String?
}

@OpenUIComponent struct ImageGallery: View {
    var images: [Photo]
    @State private var preview: Photo? = nil
    var body: some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 116))]) {
            ForEach(images.indices, id: \.self) { i in
                Button { preview = images[i] } label: {
                    ChatImage(alt: images[i].alt ?? "", src: images[i].src)
                }.buttonStyle(.plain)
            }
        }.sheet(isPresented: Binding(get: { preview != nil }, set: { if !$0 { preview = nil } })) {
            VStack {
                if let preview {
                    ChatImage(alt: preview.alt ?? "", src: preview.src)
                    Text(preview.details ?? preview.alt ?? "")
                }
                Button("Close") { preview = nil }
            }.padding()
        }
    }
}

@OpenUIComponent struct StepsItem: View {
    var title: String
    var details: String
    var body: some View { CardHeader(title: title, subtitle: details) }
}

@OpenUIComponent struct Steps: View {
    var items: [StepsItem]
    var body: some View {
        VStack(alignment: .leading) {
            ForEach(items.indices, id: \.self) { i in
                HStack(alignment: .top) { Text("\(i + 1).").bold(); items[i] }
            }
        }
    }
}

@OpenUIModel(.inline) struct Entity {
    var left: String
    var right: String
    var rightVariant: String?
}

@OpenUIComponent struct EntityList: View {
    var rows: [Entity]?
    var size: String?
    var header: Entity?
    var footer: Entity?
    var body: some View {
        VStack {
            if let header { LabeledContent(header.left, value: header.right).bold() }
            if let rows {
                ForEach(rows.indices, id: \.self) { i in LabeledContent(rows[i].left, value: rows[i].right) }
            }
            if let footer { Divider(); LabeledContent(footer.left, value: footer.right).bold() }
        }
    }
}

@OpenUIComponent struct ListItem: View {
    var title: String
    var subtitle: String?
    var image: Photo?
    var actionLabel: String?
    var action: OpenUIActionPlan?
    @Environment(\.chatActionsDisabled) private var actionsDisabled
    @Environment(\.openUITrigger) private var trigger
    var body: some View {
        HStack {
            if let image { ChatImage(alt: image.alt ?? "", src: image.src).frame(width: 48) }
            CardHeader(title: title, subtitle: subtitle)
            Spacer()
            if let action { Button(actionLabel ?? "Select") { trigger(actionLabel ?? title, action) }.disabled(actionsDisabled) }
        }
    }
}

@OpenUIComponent struct ListBlock: View {
    var items: [ListItem]
    var variant: String?
    var size: String?
    var body: some View {
        VStack {
            ForEach(items.indices, id: \.self) { i in
                HStack { if variant == "number" { Text("\(i + 1).") }; items[i] }
            }
        }
    }
}

@OpenUIComponent struct Modal: View {
    var title: String
    @OpenUIBinding var open: Bool?
    var children: OpenUIChildren
    var size: String?
    var body: some View {
        Button(title) { open = true }
            .sheet(isPresented: Binding(get: { open == true }, set: { open = $0 })) {
                VStack {
                    Text(title).font(.headline)
                    ScrollView { VStack(alignment: .leading) { children } }
                    Button("Close") { open = false }
                }.padding().frame(minWidth: 280, minHeight: 280)
            }
    }
}
