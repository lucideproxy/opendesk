import OpenDeskKit
import SwiftUI

struct MachineDetails: View {
  let machine: Machine

  var body: some View {
    CompactSheet {
      SheetArt(machine.look)
      VStack(alignment: .leading, spacing: 8) {
        PageTitle(verbatim: machine.name)
        Presence(machine: machine)
      }
      CopyField("Computer ID", value: machine.id.text)
      CopyField("Host key", value: machine.hostKey.text)
    }
  }
}
