import OpenDeskKit
import SwiftUI

struct EndedPage: View {
  let ending: Ending
  let machine: Machine
  let onRetry: () -> Void
  let onLeave: () -> Void

  var body: some View {
    ArtPage(DitherLook(scene: .doorway, seed: machine.id.text, isAwake: false)) {
      VStack(spacing: 20) {
        PageTitle(verbatim: ending.title, detail: ending.detail)
        if let retry = ending.retry {
          PrimaryButton(verbatim: retry, action: onRetry)
          Button("Back to computers", action: onLeave)
            .font(.subheadline)
        } else {
          PrimaryButton("Back to computers", action: onLeave)
        }
      }
    }
    .onAppear { AccessibilityNotification.Announcement(ending.title).post() }
  }
}
