import OpenDeskKit
import SwiftUI

struct StatsPanel: View {
  let samples: [SessionStats]
  let route: Route?

  var body: some View {
    VStack(alignment: .leading, spacing: 10) {
      if let latest = samples.last {
        LatencyBars(values: samples.compactMap(\.roundTripMs))
        Grid(alignment: .leading, horizontalSpacing: 14, verticalSpacing: 4) {
          ForEach(latest.rows(route: route), id: \.0) { name, value in
            GridRow {
              Text(name).foregroundStyle(.secondaryInk)
              Text(value).foregroundStyle(.ink).gridColumnAlignment(.trailing)
            }
            .accessibilityElement(children: .combine)
          }
        }
      } else {
        Text("Measuring").foregroundStyle(.secondaryInk)
      }
    }
    .font(.pixel(.figure))
    .padding(14)
    .background(.card.opacity(0.94), in: .rect(cornerRadius: 18))
    .fixedSize()
    .allowsHitTesting(false)
    .transition(.opacity)
  }
}

private struct LatencyBars: View {
  private static let count = 40
  private static let cell: CGFloat = 4

  let values: [Double]

  var body: some View {
    Canvas { canvas, size in
      let rows = Int(size.height / Self.cell)
      let top = max(values.max() ?? 0, 20)
      for (index, value) in values.suffix(Self.count).enumerated() {
        let height = max(Int((value / top * Double(rows)).rounded()), 1)
        for row in 0..<height {
          let cell = CGRect(
            x: CGFloat(index) * Self.cell, y: size.height - CGFloat(row + 1) * Self.cell,
            width: Self.cell - 1, height: Self.cell - 1)
          canvas.fill(Path(cell), with: .color(row == height - 1 ? .tileHighlight : .violet))
        }
      }
    }
    .frame(width: CGFloat(Self.count) * Self.cell, height: 24)
    .accessibilityHidden(true)
  }
}

extension Color {
  static let tileHighlight = Color(red: 198 / 255, green: 182 / 255, blue: 1)
}

extension SessionStats {
  fileprivate func rows(route: Route?) -> [(String, String)] {
    [
      ("Latency", Self.milliseconds(roundTripMs)),
      ("Frame rate", "\(Int(fps.rounded())) fps"),
      ("Bitrate", kbps >= 1000 ? String(format: "%.1f Mbps", kbps / 1000) : "\(Int(kbps)) kbps"),
      ("Lost", "\(packetsLost)"),
      ("Size", "\(width)×\(height)"),
      ("Encode", Self.milliseconds(encodeMs)),
      ("Decode", Self.milliseconds(decodeMs)),
      ("Route", route.map { isRelayed && $0 == .direct ? "Relayed" : $0.name } ?? ""),
    ]
  }

  private static func milliseconds(_ value: Double?) -> String {
    guard let value else { return "–" }
    return String(format: value < 10 ? "%.1f ms" : "%.0f ms", value)
  }
}

extension Route {
  fileprivate var name: String {
    switch self {
    case .direct: "Direct"
    case .cloudflare: "Cloudflare relay"
    case .coturn: "Coturn relay"
    }
  }
}

extension SessionState {
  var route: Route? {
    switch self {
    case .connected(let route, _, _): route
    case .connecting(let route), .reconnecting(let route, _): route
    case .idle, .closed: nil
    }
  }
}
