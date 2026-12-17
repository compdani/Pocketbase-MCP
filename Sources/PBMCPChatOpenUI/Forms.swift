import OpenUI
import SwiftUI

@OpenUIName("Form") @OpenUIComponent struct ChatForm: View {
    @Environment(\.chatActionsDisabled) private var actionsDisabled
    var name: String
    var buttons: Buttons
    var fields: [FormControl]?
    var body: some View {
        OpenUIForm(name) { _ in
            VStack(alignment: .leading, spacing: 16) {
                if let fields { ForEach(fields.indices, id: \.self) { i in fields[i] } }
                buttons
            }.textFieldStyle(.roundedBorder)
        }.disabled(actionsDisabled)
    }
}

@OpenUIComponent struct FormControl: View {
    var label: String
    var input: OpenUIChild
    var hint: String?
    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(label).font(.headline)
            input.accessibilityLabel(label)
            if let hint { Text(hint).font(.caption).foregroundStyle(.secondary) }
        }
    }
}

@OpenUIComponent struct Buttons: View {
    var buttons: [ChatButton]
    var direction: String?
    var body: some View {
        let layout = direction == "column" ? AnyLayout(VStackLayout()) : AnyLayout(HStackLayout())
        layout { ForEach(buttons.indices, id: \.self) { i in buttons[i] } }
    }
}

@OpenUIName("Button") @OpenUIComponent struct ChatButton: View {
    var label: String
    var action: OpenUIActionPlan?
    var variant: String?
    var type: String?
    var size: String?
    @Environment(\.chatActionsDisabled) private var actionsDisabled
    @Environment(\.openUITrigger) private var trigger
    var body: some View {
        let button = Button(label, role: type == "destructive" ? .destructive : nil) {
            trigger(label, action, validateForm: variant == nil || variant == "primary")
        }.disabled(actionsDisabled)
        if variant == nil || variant == "primary" { button.buttonStyle(.borderedProminent) }
        else { button.buttonStyle(.bordered) }
    }
}

private struct FieldError: View {
    let error: String?
    var body: some View {
        if let error { Text(error).font(.caption).foregroundStyle(.red) }
    }
}

@OpenUIComponent struct Input: View {
    var name: String
    var placeholder: String?
    var type: String?
    var rules: OpenUIRules?
    @OpenUIBinding var value: String?
    var body: some View {
        OpenUIFormField(name, value: $value, rules: rules) { field in
            if type == "password" {
                Text("Do not share passwords in chat.").foregroundStyle(.secondary)
            } else {
                TextField(placeholder ?? name, text: Binding(get: { field.value ?? "" }, set: { field.value = $0 }))
                    #if os(iOS)
                    .keyboardType(type == "number" ? .decimalPad : type == "email" ? .emailAddress : type == "url" ? .URL : .default)
                    #endif
            }
            FieldError(error: field.error)
        }
    }
}

@OpenUIComponent struct TextArea: View {
    var name: String
    var placeholder: String?
    var rows: Int?
    var rules: OpenUIRules?
    @OpenUIBinding var value: String?
    var body: some View {
        OpenUIFormField(name, value: $value, rules: rules) { field in
            TextField(placeholder ?? name, text: Binding(get: { field.value ?? "" }, set: { field.value = $0 }), axis: .vertical)
                .lineLimit(2...min(12, max(2, rows ?? 4)))
            FieldError(error: field.error)
        }
    }
}

@OpenUIModel struct SelectItem {
    var value: String
    var label: String
}

@OpenUIComponent struct Select: View {
    var name: String
    var items: [SelectItem]
    var placeholder: String?
    var rules: OpenUIRules?
    @OpenUIBinding var value: String?
    var size: String?
    var body: some View {
        OpenUIFormField(name, value: $value, rules: rules) { field in
            Picker(name, selection: field.$value) {
                Text(placeholder ?? "Select").tag(String?.none)
                ForEach(items.indices, id: \.self) { i in Text(items[i].label).tag(Optional(items[i].value)) }
            }.labelsHidden()
            FieldError(error: field.error)
        }
    }
}

@OpenUIModel struct RadioItem {
    var label: String
    var description: String
    var value: String
}

@OpenUIComponent struct RadioGroup: View {
    var name: String
    var items: [RadioItem]
    var defaultValue: String?
    var rules: OpenUIRules?
    @OpenUIBinding var value: String?
    var body: some View {
        OpenUIFormField(name, value: $value, rules: rules, default: defaultValue) { field in
            ForEach(items.indices, id: \.self) { i in
                let item = items[i]
                Button { field.value = item.value } label: {
                    Label(item.label, systemImage: field.value == item.value ? "largecircle.fill.circle" : "circle")
                }.accessibilityHint(item.description)
            }
            FieldError(error: field.error)
        }
    }
}

@OpenUIModel struct CheckBoxItem {
    var label: String
    var description: String
    var name: String
    var defaultChecked: Bool?
}

@OpenUIComponent struct CheckBoxGroup: View {
    var name: String
    var items: [CheckBoxItem]
    var rules: OpenUIRules?
    @OpenUIBinding var value: [String: Bool]?
    var body: some View {
        let initial = items.reduce(into: [String: Bool]()) { $0[$1.name] = $1.defaultChecked ?? false }
        OpenUIFormField(name, value: $value, rules: rules, default: initial) { field in
            ForEach(items.indices, id: \.self) { i in
                let item = items[i]
                Toggle(item.label, isOn: Binding(get: { field.value?[item.name] ?? false }, set: { checked in
                    var values = field.value ?? initial
                    values[item.name] = checked
                    field.value = values
                })).accessibilityHint(item.description)
            }
            FieldError(error: field.error)
        }
    }
}

@OpenUIModel struct ChipItem {
    var value: String
    var label: String
    var icon: OpenUIValue?
    var disabled: Bool?
}

@OpenUIComponent struct Chips: View {
    var name: String
    var type: String?
    var items: [ChipItem]?
    var rules: OpenUIRules?
    var defaultValue: OpenUIValue?
    var body: some View {
        let options = items ?? []
        OpenUIFormField(name, rules: rules, default: defaultValue) { (field: OpenUIField<OpenUIValue?>) in
            let selected = field.value?.arrayValue?.compactMap(\.stringValue) ?? [field.value?.stringValue].compactMap { $0 }
            ScrollView(.horizontal) {
                HStack {
                    ForEach(options.indices, id: \.self) { i in
                        let item = options[i]
                        let active = selected.contains(item.value)
                        Button {
                            let next = active ? selected.filter { $0 != item.value } : selected + [item.value]
                            field.value = type == "multiple" ? .array(next.map { .string($0) }) : .string(item.value)
                        } label: {
                            Label(item.label, systemImage: active ? "checkmark.circle.fill" : "circle")
                        }.buttonStyle(.bordered).disabled(item.disabled == true)
                    }
                }
            }
            FieldError(error: field.error)
        }
    }
}

@OpenUIName("Slider") @OpenUIComponent struct SliderField: View {
    var name: String
    var variant: String
    var min: Double
    var max: Double
    var step: Double?
    var defaultValue: [Double]?
    var label: String?
    var rules: OpenUIRules?
    @OpenUIBinding var value: [Double]?
    var body: some View {
        if min < max, (max - min).isFinite {
            OpenUIFormField(name, value: $value, rules: rules, default: defaultValue ?? [min]) { field in
                let values = field.value ?? [min]
                let stride = Swift.min(max - min, Swift.max(step ?? 1, (max - min) / 10000))
                ForEach(0..<Swift.min(2, values.count), id: \.self) { i in
                    Text(values[i], format: .number)
                    Slider(value: Binding(get: { Swift.min(max, Swift.max(min, values[i])) }, set: { v in
                        var updated = values
                        updated[i] = v
                        field.value = updated.sorted()
                    }), in: min...max, step: stride) { Text(label ?? name) }
                }
                FieldError(error: field.error)
            }
        }
    }
}

@OpenUIName("DatePicker") @OpenUIComponent struct DateField: View {
    var name: String
    var mode: String?
    var rules: OpenUIRules?
    @OpenUIBinding var value: OpenUIValue?
    var body: some View {
        OpenUIFormField(name, value: $value, rules: rules) { field in
            let range = mode == "range"
            let format = Date.ISO8601FormatStyle(timeZone: .current).year().month().day()
            ForEach(0..<(range ? 2 : 1), id: \.self) { i in
                let key = i == 0 ? "from" : "to"
                let raw = range ? field.value?[key: key]?.stringValue : field.value?.stringValue
                let selection = Binding<Date>(get: {
                    (try? format.parse(raw ?? "")) ?? Date()
                }, set: { date in
                    let next = OpenUIValue.string(format.format(date))
                    let other = i == 0 ? "to" : "from"
                    field.value = range ? .record([(key, next), (other, field.value?[key: other] ?? .null)]) : next
                })
                if raw == nil {
                    Button(range ? "Add " + key + " date" : "Choose date") { selection.wrappedValue = Date() }
                } else {
                    DatePicker(range ? key.capitalized : name, selection: selection, displayedComponents: .date)
                }
            }
            FieldError(error: field.error)
        }
    }
}

@OpenUIModel struct SwitchItem {
    var label: String?
    var description: String?
    var name: String
    var defaultChecked: Bool?
}

@OpenUIComponent struct SwitchGroup: View {
    var name: String
    var items: [SwitchItem]
    var variant: String?
    @OpenUIBinding var value: [String: Bool]?
    var body: some View {
        let initial = items.reduce(into: [String: Bool]()) { $0[$1.name] = $1.defaultChecked ?? false }
        OpenUIFormField(name, value: $value, default: initial) { field in
            ForEach(items.indices, id: \.self) { i in
                let item = items[i]
                Toggle(item.label ?? item.name, isOn: Binding(get: { field.value?[item.name] ?? false }, set: { flag in
                    var next = field.value ?? initial
                    next[item.name] = flag
                    field.value = next
                })).toggleStyle(.switch)
            }
        }
    }
}

@OpenUIComponent struct OptionCard: View {
    var value: String
    var title: String
    var subtitle: String?
    var topContent: OpenUIChild?
    var disabled: Bool?
    var body: some View {
        VStack(alignment: .leading) {
            topContent
            Text(title).bold()
            if let subtitle { Text(subtitle).font(.caption) }
        }.padding(8)
    }
}

@OpenUIComponent struct OptionCards: View {
    var name: String
    var type: String?
    var items: [OptionCard]?
    var rules: OpenUIRules?
    var defaultValue: OpenUIValue?
    var body: some View {
        let options = items ?? []
        OpenUIFormField(name, rules: rules, default: defaultValue) { (field: OpenUIField<OpenUIValue?>) in
            let selected = field.value?.arrayValue?.compactMap(\.stringValue) ?? [field.value?.stringValue].compactMap { $0 }
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 110))]) {
                ForEach(options.indices, id: \.self) { i in
                    let item = options[i]
                    let active = selected.contains(item.value)
                    Button {
                        let next = active ? selected.filter { $0 != item.value } : selected + [item.value]
                        field.value = type == "multiple" ? .array(next.map { .string($0) }) : .string(item.value)
                    } label: { item }
                        .buttonStyle(.bordered).tint(active ? Color.accentColor : .secondary)
                        .disabled(item.disabled == true).accessibilityAddTraits(active ? .isSelected : [])
                }
            }
            FieldError(error: field.error)
        }
    }
}

@OpenUIModel(.inline) struct EditColumn {
    var type: String
    var key: String?
    var header: String?
    var width: Double?
    var options: [OpenUIValue]?
}

@OpenUIModel(.inline) struct EditRow {
    var id: String
    var values: [OpenUIValue]
}

@OpenUIComponent struct EditableTable: View {
    var name: String?
    var columns: [EditColumn]?
    var data: [EditRow]?
    var body: some View {
        let headers = columns ?? []
        let rows = data ?? []
        ScrollView(.horizontal) {
            Grid(alignment: .leading) {
                GridRow {
                    ForEach(headers.indices, id: \.self) { i in Text(headers[i].header ?? headers[i].key ?? "").bold() }
                }
                ForEach(rows.indices, id: \.self) { row in
                    GridRow {
                        ForEach(headers.indices, id: \.self) { col in
                            cell(headers[col], row: rows[row], index: col)
                        }
                    }
                }
            }
        }
    }

    private func cell(_ column: EditColumn, row: EditRow, index: Int) -> some View {
        let key = [name ?? "table", row.id, column.key ?? String(index)].joined(separator: ".")
        let initial = row.values.indices.contains(index) ? row.values[index].displayString : ""
        return OpenUIFormField(key, default: initial) { (field: OpenUIField<String>) in
            if let options = column.options, column.type == "select" {
                Picker(key, selection: field.$value) {
                    ForEach(options.indices, id: \.self) { i in
                        Text(options[i][key: "label"]?.displayString ?? "").tag(options[i][key: "value"]?.displayString ?? "")
                    }
                }.labelsHidden()
            } else {
                TextField(column.header ?? key, text: field.$value).textFieldStyle(.roundedBorder)
            }
        }.frame(width: min(320, max(90, column.width ?? 140)))
    }
}
