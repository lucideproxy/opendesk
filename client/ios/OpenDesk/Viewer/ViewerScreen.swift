import OpenDeskKit
import SwiftUI

struct ViewerScreen: View {
  let machine: Machine
  let account: Account
  @Environment(\.dismiss) private var dismiss
  @State private var viewer: Viewer?

  var body: some View {
    ZStack {
      Color.black.ignoresSafeArea()
      if let viewer {
        LiveScreen(viewer: viewer) { dismiss() }
      }
    }
    .environment(\.colorScheme, .dark)
    .statusBarHidden()
    .persistentSystemOverlays(.hidden)
    .defersSystemGestures(on: .all)
    .interactiveDismissDisabled()
    .onAppear(perform: open)
    .onDisappear { viewer?.session.leave() }
  }

  private func open() {
    guard viewer == nil else { return }
    viewer = Viewer(machine: machine, account: account)
    if viewer == nil { dismiss() }
  }
}
