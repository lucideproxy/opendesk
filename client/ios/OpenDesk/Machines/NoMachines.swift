import OpenDeskKit
import SwiftUI

struct NoMachines: View {
  let server: ServerAddress?
  let isPairing: Bool
  let onPair: () -> Void

  var body: some View {
    ArtPage(DitherLook(scene: .desk)) {
      VStack(spacing: 20) {
        PageTitle(
          "No computers yet",
          detail: "Install OpenDesk on a computer and set its server to this address.")
        if let server { CopyField(value: server.origin) }
        PrimaryButton("Pair a computer", action: onPair)
          .opacity(isPairing ? 0 : 1)
      }
    }
  }
}
