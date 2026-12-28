import SwiftUI

struct SheetArt: View {
  let look: DitherLook
  @Environment(\.verticalSizeClass) private var vertical

  init(_ look: DitherLook) {
    self.look = look
  }

  var body: some View {
    if vertical != .compact {
      DitherView(look)
        .frame(height: 132)
        .clipShape(.rect(cornerRadius: Corner.card))
        .padding(.top, 8)
    }
  }
}
