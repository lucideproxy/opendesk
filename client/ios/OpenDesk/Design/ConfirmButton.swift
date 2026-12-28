import SwiftUI

struct ConfirmButton: View {
  let title: LocalizedStringKey
  var isBusy = false
  let action: () -> Void
  @Environment(\.isEnabled) private var isEnabled

  init(_ title: LocalizedStringKey, isBusy: Bool = false, action: @escaping () -> Void) {
    self.title = title
    self.isBusy = isBusy
    self.action = action
  }

  var body: some View {
    Button(action: action) {
      Text(title)
        .fontWeight(.semibold)
        .foregroundStyle(isEnabled ? AnyShapeStyle(.white) : AnyShapeStyle(.secondaryInk))
        .opacity(isBusy ? 0 : 1)
        .overlay { if isBusy { ProgressView().tint(.white) } }
    }
    .buttonStyle(.glassProminent)
    .tint(isEnabled ? .violet : .clear)
    .allowsHitTesting(!isBusy)
    .accessibilityValue(isBusy ? "In progress" : "")
  }
}
