import OpenUI
import PBMCPChatUI
import SwiftUI

/// Set direction to row and wrap to true for a responsive dashboard grid.
@OpenUIComponent struct Stack: View {
    var children: OpenUIChildren
    var direction: String?
    var gap: String?
    var align: String?
    var justify: String?
    var wrap: Bool?

    var body: some View {
        let spacing: CGFloat = ["none": 0, "xs": 4, "s": 8, "m": 12, "l": 16, "xl": 24, "2xl": 32][gap ?? "m"] ?? 12
        if direction == "row", wrap == true {
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 144), spacing: spacing)], spacing: spacing) { children }
        } else if direction == "row" {
            ViewThatFits(in: .horizontal) {
                HStack(alignment: .top, spacing: spacing) { children }
                VStack(alignment: .leading, spacing: spacing) { children }
            }
        } else {
            VStack(alignment: align == "center" ? .center : .leading, spacing: spacing) { children }
        }
    }
}

@OpenUIComponent struct Card: View {
    var children: OpenUIChildren
    var variant: String?
    var direction: String?
    var gap: String?
    var align: String?
    var justify: String?
    var wrap: Bool?
    var body: some View {
        Stack(children: children, direction: direction, gap: gap, align: align, justify: justify, wrap: wrap)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(14)
            .background(.secondary.opacity(variant == "clear" ? 0 : 0.06), in: .rect(cornerRadius: 16))
            .overlay(RoundedRectangle(cornerRadius: 16).stroke(.secondary.opacity(0.16)))
    }
}

@OpenUIComponent struct CardHeader: View {
    var title: String?
    var subtitle: String?
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if let title { Text(title).font(.title3.bold()).accessibilityAddTraits(.isHeader) }
            if let subtitle { Text(subtitle).foregroundStyle(.secondary) }
        }
    }
}

@OpenUIComponent struct TextContent: View {
    var text: String
    var size: String?
    var body: some View {
        SafeMarkdownView(text).font(size?.hasPrefix("large") == true ? .title3 : .body)
            .fontWeight(size?.hasSuffix("heavy") == true ? .bold : .regular)
    }
}

/// Dashboard metric, formatted value and optional comparison.
@OpenUIComponent struct KPI: View {
    var label: String
    var value: String
    var comparison: String?
    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(label).foregroundStyle(.secondary)
            Text(value).font(.title2.bold()).monospacedDigit()
            if let comparison { Text(comparison).font(.caption).foregroundStyle(.secondary) }
        }.frame(maxWidth: .infinity, alignment: .leading).padding(12)
            .background(.tint.opacity(0.07), in: .rect(cornerRadius: 12))
            .accessibilityElement(children: .combine)
    }
}

@OpenUIComponent struct TagBlock: View {
    var tags: [String]
    var size: String?
    var body: some View {
        ScrollView(.horizontal) {
            HStack {
                ForEach(tags.indices, id: \.self) { i in
                    Text(tags[i]).font(.caption).padding(6).background(.secondary.opacity(0.1), in: Capsule())
                }
            }
        }
    }
}

@OpenUIComponent struct Separator: View {
    var orientation: String?
    var decorative: Bool?
    var body: some View {
        if orientation == "vertical" { Rectangle().fill(.secondary.opacity(0.25)).frame(width: 1) }
        else { Divider() }
    }
}

@OpenUIComponent struct Carousel: View {
    var children: OpenUIChildren
    var variant: String?
    var body: some View {
        ScrollView(.horizontal) {
            HStack(alignment: .top) {
                ForEach(children.indices, id: \.self) { i in
                    VStack(alignment: .leading) { children[i] }.frame(width: 254)
                        .padding(10).background(.secondary.opacity(variant == "sunk" ? 0.1 : 0.05), in: .rect(cornerRadius: 14))
                }
            }.scrollTargetLayout()
        }.scrollTargetBehavior(.viewAligned)
    }
}

@OpenUIName("Image") @OpenUIComponent struct ChatImage: View {
    var alt: String
    var src: String?
    var body: some View {
        if let src, let url = URL(string: src), url.scheme?.lowercased() == "https" {
            AsyncImage(url: url) { phase in
                if let image = phase.image { image.resizable().scaledToFit().accessibilityLabel(alt) }
                else { Text(alt) }
            }.frame(maxHeight: 280).clipShape(.rect(cornerRadius: 12))
        } else { Text(alt) }
    }
}

@OpenUIModel struct Col {
    var label: String
    var data: [OpenUIValue]
    var type: String?
}

@OpenUIName("Table") @OpenUIComponent struct DataTable: View {
    var columns: [Col]
    var body: some View {
        ScrollView(.horizontal) {
            Grid(alignment: .leading, horizontalSpacing: 22, verticalSpacing: 10) {
                GridRow {
                    ForEach(columns.indices, id: \.self) { i in Text(columns[i].label).font(.headline) }
                }
                ForEach(0..<(columns.map { $0.data.count }.max() ?? 0), id: \.self) { row in
                    Divider()
                    GridRow {
                        ForEach(columns.indices, id: \.self) { i in
                            let data = columns[i].data
                            Text(data.indices.contains(row) ? data[row].displayString : "—").monospacedDigit()
                        }
                    }
                }
            }
        }
    }
}

@OpenUIComponent struct TabItem: View {
    var value: String
    var trigger: String
    var content: OpenUIChildren
    var body: some View { VStack(alignment: .leading) { content } }
}

@OpenUIComponent struct Tabs: View {
    var items: [TabItem]
    @State private var selected = 0
    var body: some View {
        VStack {
            Picker("View", selection: $selected) {
                ForEach(items.indices, id: \.self) { i in Text(items[i].trigger).tag(i) }
            }.pickerStyle(.segmented)
            if items.indices.contains(selected) { items[selected] }
        }
    }
}

@OpenUIComponent struct AccordionItem: View {
    var value: String
    var trigger: String
    var content: OpenUIChildren
    var body: some View { DisclosureGroup(trigger) { content } }
}

@OpenUIComponent struct Accordion: View {
    var items: [AccordionItem]
    var body: some View { VStack { ForEach(items.indices, id: \.self) { i in items[i] } } }
}
