import SwiftUI

struct ProblemText: View {
  let message: String?

  init(_ message: String?) {
    self.message = message
  }

  var body: some View {
    if let message {
      Text(message)
        .font(.subheadline)
        .foregroundStyle(.problem)
        .fixedSize(horizontal: false, vertical: true)
        .transition(.opacity)
        .onAppear { announce(message) }
        .onChange(of: message) { announce(message) }
    }
  }

  private func announce(_ message: String) {
    AccessibilityNotification.Announcement(message).post()
  }
}
