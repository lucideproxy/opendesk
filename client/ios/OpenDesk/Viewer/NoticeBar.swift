import SwiftUI

struct NoticeBar: View {
  let text: String
  let onDismiss: () -> Void

  var body: some View {
    HStack(alignment: .firstTextBaseline, spacing: 12) {
      Text(text)
        .font(.footnote)
        .foregroundStyle(.ink)
        .fixedSize(horizontal: false, vertical: true)
      Button("Dismiss", systemImage: "xmark", action: onDismiss)
        .labelStyle(.iconOnly)
        .foregroundStyle(.secondaryInk)
        .buttonStyle(.plain)
        .contentShape(.rect.inset(by: -14))
    }
    .padding(14)
    .background(.card, in: .rect(cornerRadius: 18))
    .frame(maxWidth: 420, alignment: .leading)
    .transition(.opacity)
    .onAppear { AccessibilityNotification.Announcement(text).post() }
  }
}
