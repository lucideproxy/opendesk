import OpenDeskKit
import SwiftUI

struct ConnectingCover: View {
  let machine: Machine
  let isLeaving: Bool
  let onGone: () -> Void

  private var look: DitherLook {
    var look = DitherLook(scene: .doorway, seed: machine.id.text)
    look.cell = 4
    look.isDissolved = isLeaving
    return look
  }

  var body: some View {
    ZStack(alignment: .topLeading) {
      DitherView(look, onDissolved: onGone)
        .ignoresSafeArea()
      Text("Connecting to \(machine.name)")
        .font(.pixel(.heading))
        .foregroundStyle(.ink)
        .frame(maxWidth: 300, alignment: .leading)
        .padding(24)
        .opacity(isLeaving ? 0 : 1)
        .accessibilityAddTraits(.updatesFrequently)
    }
    .animation(.easeOut(duration: 0.15), value: isLeaving)
  }
}
