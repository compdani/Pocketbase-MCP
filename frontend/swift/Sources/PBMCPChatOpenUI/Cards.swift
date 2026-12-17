import OpenUI
import SwiftUI

@OpenUIComponent struct Icon: View {
    var name: String
    var category: String?
    var body: some View {
        let symbols = ["circle-check": "checkmark.circle", "heart": "heart", "star": "star",
                       "map-pin": "mappin", "calendar": "calendar", "wifi": "wifi", "sun": "sun.max",
                       "trending-up": "chart.line.uptrend.xyaxis", "arrow-right": "arrow.right",
                       "plane": "airplane", "hotel": "bed.double", "dollar-sign": "dollarsign.circle"]
        Image(systemName: symbols[name] ?? "circle.fill").accessibilityLabel(name)
    }
}

@OpenUIComponent struct IconButton: View {
    var name: String
    var icon: Icon
    var action: OpenUIActionPlan?
    var variant: String?
    var size: String?
    var shape: String?
    @Environment(\.chatActionsDisabled) private var actionsDisabled
    @Environment(\.openUITrigger) private var trigger
    var body: some View {
        Button { trigger(name, action) } label: { icon }.accessibilityLabel(name).buttonStyle(.bordered).disabled(actionsDisabled)
    }
}

@OpenUIComponent struct Tag: View {
    var text: String
    var icon: Icon?
    var size: String?
    var variant: String?
    var body: some View {
        HStack { icon; Text(text) }.font(.caption).padding(6).background(.thinMaterial, in: Capsule())
    }
}

@OpenUIName("Text") @OpenUIComponent struct PlainText: View {
    var variant: String?
    var value: String
    var subtext: String?
    var subtextVariant: String?
    var size: String?
    var body: some View {
        VStack(alignment: .leading) {
            Text(value)
            if let subtext { Text(subtext).font(.caption).foregroundStyle(.secondary) }
        }
    }
}

@OpenUIComponent struct BoldText: View {
    var variant: String?
    var value: String
    var subtext: String?
    var subtextVariant: String?
    var size: String?
    var body: some View {
        PlainText(variant: variant, value: value, subtext: subtext, subtextVariant: subtextVariant, size: size).bold()
    }
}

@OpenUIComponent struct IconText: View {
    var icon: Icon
    var iconVariant: String?
    var iconSize: String?
    var title: String
    var subtitle: String?
    var bold: Bool?
    var layout: String?
    var body: some View {
        let stack = layout == "vertical" ? AnyLayout(VStackLayout()) : AnyLayout(HStackLayout())
        stack { icon.foregroundStyle(.tint); CardHeader(title: title, subtitle: subtitle) }
    }
}

@OpenUIComponent struct ImageText: View {
    var src: String
    var alt: String?
    var title: String
    var subtitle: String?
    var bold: Bool?
    var layout: String?
    var imageSize: Double?
    var body: some View {
        let stack = layout == "vertical" ? AnyLayout(VStackLayout()) : AnyLayout(HStackLayout())
        stack {
            ChatImage(alt: alt ?? title, src: src).frame(width: min(180, max(24, imageSize ?? 48)))
            CardHeader(title: title, subtitle: subtitle)
        }
    }
}

@OpenUIComponent struct ImageTextLarge: View {
    var src: String
    var alt: String?
    var title: String
    var subtitle: String?
    var bold: Bool?
    var body: some View {
        VStack(alignment: .leading) {
            ChatImage(alt: alt ?? title, src: src)
            CardHeader(title: title, subtitle: subtitle)
        }
    }
}

@OpenUIModel(.inline) struct Trend {
    var direction: String
    var value: Double
}

@OpenUIComponent struct MetricIndicatorInline: View {
    var value: String
    var subtext: String?
    var trend: Trend?
    var body: some View {
        HStack {
            Text(value).font(.title3.bold())
            if let subtext { Text(subtext).foregroundStyle(.secondary) }
            if let trend {
                Label("\(trend.value.formatted())%", systemImage: trend.direction == "up" ? "arrow.up" : "arrow.down")
                    .font(.caption)
            }
        }
    }
}

@OpenUIComponent struct MetricIndicatorWithStrikethrough: View {
    var value: String
    var subtext: String?
    var previousValue: String?
    var trend: Trend?
    var body: some View {
        VStack(alignment: .leading) {
            if let previousValue { Text(previousValue).strikethrough().foregroundStyle(.secondary) }
            MetricIndicatorInline(value: value, subtext: subtext, trend: trend)
        }
    }
}

@OpenUIComponent struct SnippetCardItem: View {
    var id: String?
    var lhs: OpenUIChild
    var rhs: OpenUIChild?
    var body: some View { HStack { lhs; Spacer(); rhs } }
}

@OpenUIComponent struct OverviewCardItem: View {
    var id: String?
    var top: OpenUIChild
    var bottom: MetricIndicatorInline?
    var body: some View { VStack(alignment: .leading, spacing: 12) { top; bottom } }
}

@OpenUIModel enum CardTitle {
    case text(String)
    case tag(Tag)
}

@OpenUIComponent struct ContextCardItem: View {
    var id: String?
    var title: CardTitle
    @OpenUIName("body") var detail: String?
    var bgColor: String?
    var bgImageSrc: String?
    var bgImageAlt: String?
    var body: some View {
        VStack(alignment: .leading) {
            if let bgImageSrc { ChatImage(alt: bgImageAlt ?? "", src: bgImageSrc) }
            switch title {
            case .text(let title): Text(title).font(.headline)
            case .tag(let tag): tag
            }
            if let detail { Text(detail) }
        }
    }
}

@OpenUIComponent struct VisualCardItem: View {
    @OpenUIName("body") var caption: BoldText
    var id: String?
    var bgImageSrc: String?
    var tag: Tag?
    var bgImageAlt: String?
    var body: some View {
        ZStack(alignment: .bottomLeading) {
            if let bgImageSrc { ChatImage(alt: bgImageAlt ?? "", src: bgImageSrc) }
            caption.padding(10).background(.regularMaterial, in: .rect(cornerRadius: 10)).padding(8)
        }.overlay(alignment: .topLeading) { tag.padding(8) }
    }
}

@OpenUIModel(.inline) struct CardFooter {
    var price: Price?
    var button: ChatButton?
}

@OpenUIComponent struct CompositeCardItem: View {
    var id: String?
    var header: OpenUIChild?
    @OpenUIName("body") var content: OpenUIChildren?
    var footer: CardFooter?
    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            header
            content
            HStack { footer?.price; Spacer(); footer?.button }
        }
    }
}

private struct CardCollection: View {
    let items: OpenUIChildren
    let layout: String?
    let action: OpenUIActionPlan?
    let gap: OpenUIValue?
    @Environment(\.chatActionsDisabled) private var actionsDisabled
    @Environment(\.openUITrigger) private var trigger

    @ViewBuilder private var cards: some View {
        ForEach(items.indices, id: \.self) { i in
            VStack(alignment: .leading) {
                items[i]
                if let action {
                    Button("Select") {
                        trigger("Select", action, itemContext: .record([("itemIndex", .number(Double(i)))]))
                    }.buttonStyle(.bordered).disabled(actionsDisabled)
                }
            }.padding(10).frame(maxWidth: .infinity, alignment: .leading)
                .background(.secondary.opacity(0.08), in: .rect(cornerRadius: 14))
                .frame(width: layout == "carousel" ? 240 : nil)
        }
    }

    var body: some View {
        let spacing = max(0, min(40, gap?.numberValue ?? 12))
        if layout == "carousel" {
            ScrollView(.horizontal) { HStack(alignment: .top, spacing: spacing) { cards } }
        } else {
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 160), spacing: spacing)], spacing: spacing) { cards }
        }
    }
}

@OpenUIComponent struct VisualCardBlock: View {
    var items: OpenUIChildren
    var layout: String?
    var responsive: Bool?
    var action: OpenUIActionPlan?
    var gap: OpenUIValue?
    var body: some View { CardCollection(items: items, layout: layout, action: action, gap: gap) }
}

@OpenUIComponent struct SnippetCardBlock: View {
    var items: OpenUIChildren
    var layout: String?
    var responsive: Bool?
    var action: OpenUIActionPlan?
    var gap: OpenUIValue?
    var body: some View { CardCollection(items: items, layout: layout, action: action, gap: gap) }
}

@OpenUIComponent struct OverviewCardBlock: View {
    var items: OpenUIChildren
    var layout: String?
    var responsive: Bool?
    var action: OpenUIActionPlan?
    var gap: OpenUIValue?
    var body: some View { CardCollection(items: items, layout: layout, action: action, gap: gap) }
}

@OpenUIComponent struct ContextCardBlock: View {
    var items: OpenUIChildren
    var layout: String?
    var responsive: Bool?
    var action: OpenUIActionPlan?
    var gap: OpenUIValue?
    var body: some View { CardCollection(items: items, layout: layout, action: action, gap: gap) }
}

@OpenUIComponent struct CompositeCardBlock: View {
    var items: OpenUIChildren
    var layout: String?
    var responsive: Bool?
    var action: OpenUIActionPlan?
    var gap: OpenUIValue?
    var body: some View { CardCollection(items: items, layout: layout, action: action, gap: gap) }
}

@OpenUIModel enum Price: View {
    case bold(BoldText)
    case metric(MetricIndicatorWithStrikethrough)
    var body: some View {
        switch self {
        case .bold(let text): text
        case .metric(let indicator): indicator
        }
    }
}
