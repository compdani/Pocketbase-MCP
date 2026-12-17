import Charts
import OpenUI
import SwiftUI

@OpenUIModel struct Series {
    var category: String
    var values: [OpenUIValue]
}

private struct Sample: Identifiable {
    let id: Int
    let label: String
    let category: String
    let value: Double
}

private struct Plot: View {
    enum Kind { case bar, horizontal, line, area }
    let kind: Kind
    let labels: [String]
    let series: [Series]
    let variant: String?
    let xLabel: String?
    let yLabel: String?
    let height: Double?

    var stackGroups: [String: String]? = nil

    private var samples: [Sample] {
        var result = [Sample]()
        for group in series {
            for (label, raw) in zip(labels, group.values) {
                guard let value = raw.numberValue, value.isFinite else { continue }
                result.append(Sample(id: result.count, label: label, category: group.category, value: value))
            }
        }
        return result
    }

    var body: some View {
        Chart(samples) { point in
            let x = PlottableValue.value("Category", point.label)
            let y = PlottableValue.value("Value", point.value)
            let color = PlottableValue.value("Series", point.category)
            switch kind {
            case .line:
                LineMark(x: x, y: y).foregroundStyle(by: color)
                    .interpolationMethod(variant == "step" ? .stepCenter : variant == "natural" ? .catmullRom : .linear)
            case .area:
                AreaMark(x: x, y: y, stacking: .unstacked).foregroundStyle(by: color).opacity(0.23)
                LineMark(x: x, y: y).foregroundStyle(by: color)
            case .bar:
                if let stackGroups {
                    BarMark(x: x, y: y).foregroundStyle(by: color)
                        .position(by: .value("Group", stackGroups[point.category] ?? point.category))
                } else if variant == "stacked" { BarMark(x: x, y: y).foregroundStyle(by: color) }
                else { BarMark(x: x, y: y).foregroundStyle(by: color).position(by: color) }
            case .horizontal:
                if variant == "stacked" { BarMark(x: y, y: x).foregroundStyle(by: color) }
                else { BarMark(x: y, y: x).foregroundStyle(by: color).position(by: color) }
            }
        }
        .chartXAxisLabel(xLabel ?? "")
        .chartYAxisLabel(yLabel ?? "")
        .frame(height: min(520, max(160, height ?? 240)))
    }
}

@OpenUIComponent struct BarChart: View {
    var labels: [String]
    var series: [Series]
    var variant: String?
    var xLabel: String?
    var yLabel: String?
    var height: Double?
    var stackGroups: [String: String]?
    var body: some View {
        Plot(kind: .bar, labels: labels, series: series, variant: variant,
             xLabel: xLabel, yLabel: yLabel, height: height, stackGroups: stackGroups)
    }
}

@OpenUIComponent struct HorizontalBarChart: View {
    var labels: [String]
    var series: [Series]
    var variant: String?
    var xLabel: String?
    var yLabel: String?
    var body: some View {
        Plot(kind: .horizontal, labels: labels, series: series, variant: variant,
             xLabel: xLabel, yLabel: yLabel, height: nil)
    }
}

@OpenUIComponent struct LineChart: View {
    var labels: [String]
    var series: [Series]
    var variant: String?
    var xLabel: String?
    var yLabel: String?
    var height: Double?
    var body: some View {
        Plot(kind: .line, labels: labels, series: series, variant: variant,
             xLabel: xLabel, yLabel: yLabel, height: height)
    }
}

@OpenUIComponent struct AreaChart: View {
    var labels: [String]
    var series: [Series]
    var variant: String?
    var xLabel: String?
    var yLabel: String?
    var height: Double?
    var body: some View {
        Plot(kind: .area, labels: labels, series: series, variant: variant,
             xLabel: xLabel, yLabel: yLabel, height: height)
    }
}

@OpenUIComponent struct PieChart: View {
    var labels: [String]
    var values: [Double]
    var variant: String?
    var appearance: String?
    var body: some View {
        Chart(0..<min(labels.count, values.count), id: \.self) { i in
            if values[i].isFinite && values[i] > 0 {
                SectorMark(angle: .value("Value", values[i]),
                           innerRadius: .ratio(variant == "donut" ? 0.68 : 0), angularInset: 1)
                    .foregroundStyle(by: .value("Category", labels[i]))
            }
        }.frame(height: 240)
    }
}

@OpenUIModel struct Point {
    var x: Double
    var y: Double
    var z: Double?
}

@OpenUIModel struct ScatterSeries {
    var name: String
    var points: [Point]
}

@OpenUIComponent struct ScatterChart: View {
    var datasets: [ScatterSeries]
    var xLabel: String?
    var yLabel: String?
    var body: some View {
        Chart {
            ForEach(datasets.indices, id: \.self) { i in
                ForEach(datasets[i].points.indices, id: \.self) { j in
                    let point = datasets[i].points[j]
                    PointMark(x: .value("X", point.x), y: .value("Y", point.y))
                        .symbolSize(min(800, max(12, point.z ?? 40)))
                        .foregroundStyle(by: .value("Series", datasets[i].name))
                }
            }
        }.chartXAxisLabel(xLabel ?? "").chartYAxisLabel(yLabel ?? "").frame(height: 240)
    }
}

@OpenUIModel struct Slice {
    var category: String
    var value: Double
}

@OpenUIComponent struct SingleStackedBarChart: View {
    var labels: [String]
    var values: [Double]
    var body: some View {
        Chart(0..<min(labels.count, values.count), id: \.self) { i in
            BarMark(x: .value("Value", values[i]), y: .value("Total", ""))
                .foregroundStyle(by: .value("Category", labels[i]))
        }.chartYAxis(.hidden).frame(height: 90)
    }
}

private let palette: [Color] = [.blue, .orange, .purple, .teal, .pink, .indigo]

@OpenUIComponent struct RadialChart: View {
    var labels: [String]
    var values: [Double]
    var body: some View {
        let count = min(labels.count, values.count)
        let peak = max(1, values.max() ?? 0)
        VStack(alignment: .leading) {
            ZStack {
                ForEach(0..<count, id: \.self) { i in
                    let width = 84 / CGFloat(max(count, 1))
                    Circle().trim(from: 0, to: max(0, values[i]) / peak)
                        .stroke(palette[i % palette.count], lineWidth: width * 0.8)
                        .padding(width * (CGFloat(i) + 0.5))
                }
            }.rotationEffect(.degrees(-90)).frame(height: 200)
            ForEach(0..<count, id: \.self) { i in
                LabeledContent(labels[i], value: values[i], format: .number).foregroundStyle(palette[i % palette.count])
            }
        }
    }
}

@OpenUIComponent struct RadarChart: View {
    var labels: [String]
    var series: [Series]

    private func position(_ index: Int, _ fraction: Double, _ size: CGSize) -> CGPoint {
        let angle = Double(index) * 2 * .pi / Double(max(1, labels.count)) - .pi / 2
        let radius = min(size.width, size.height) * 0.36 * fraction
        return CGPoint(x: size.width / 2 + cos(angle) * radius, y: size.height / 2 + sin(angle) * radius)
    }

    var body: some View {
        let peak = max(1, series.flatMap { $0.values.compactMap(\.numberValue) }.max() ?? 0)
        VStack(alignment: .leading) {
            Canvas { context, size in
                for i in labels.indices {
                    var axis = Path()
                    axis.move(to: position(i, 0, size))
                    axis.addLine(to: position(i, 1, size))
                    context.stroke(axis, with: .color(.secondary.opacity(0.45)))
                    context.draw(Text(labels[i]).font(.caption), at: position(i, 1.2, size))
                }
                for (index, group) in series.enumerated() {
                    var path = Path()
                    for (i, value) in group.values.prefix(labels.count).enumerated() {
                        let point = position(i, max(0, value.numberValue ?? 0) / peak, size)
                        if i == 0 { path.move(to: point) } else { path.addLine(to: point) }
                    }
                    path.closeSubpath()
                    let color = palette[index % palette.count]
                    context.fill(path, with: .color(color.opacity(0.12)))
                    context.stroke(path, with: .color(color), lineWidth: 2)
                }
            }.frame(height: 260)
            ForEach(series.indices, id: \.self) { i in
                Text(series[i].category).foregroundStyle(palette[i % palette.count])
                    .accessibilityValue(zip(labels, series[i].values).map { $0 + " " + $1.displayString }.joined(separator: ", "))
            }
        }
    }
}
