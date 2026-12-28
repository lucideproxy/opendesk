import OpenDeskKit
import SwiftUI

struct Presence: View {
  let machine: Machine

  private var text: String { machine.presence(at: .now) }
  private var spoken: String {
    machine.isOnline || machine.lastSeenAt == nil ? text : "Offline, \(text)"
  }

  var body: some View {
    HStack(spacing: 7) {
      Rectangle()
        .fill(machine.isOnline ? AnyShapeStyle(.online) : AnyShapeStyle(.secondaryInk))
        .frame(width: 8, height: 8)
        .accessibilityHidden(true)
      Text(text)
        .font(.subheadline)
        .foregroundStyle(.secondaryInk)
        .accessibilityLabel(spoken)
    }
  }
}

extension Machine {
  func presence(at now: Date) -> String {
    if isOnline { return "Online" }
    guard let lastSeenAt else { return "Offline" }
    if now.timeIntervalSince(lastSeenAt) < 60 { return "Last seen just now" }
    let ago = RelativeDateTimeFormatter()
    ago.unitsStyle = .full
    return "Last seen \(ago.localizedString(for: lastSeenAt, relativeTo: now))"
  }
}
