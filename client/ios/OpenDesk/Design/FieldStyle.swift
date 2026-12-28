import SwiftUI

struct FlatField: TextFieldStyle {
  func _body(configuration: TextField<Self._Label>) -> some View {
    configuration
      .padding(.horizontal, 16)
      .frame(minHeight: 52)
      .background(.field, in: .rect(cornerRadius: Corner.field))
  }
}

extension TextFieldStyle where Self == FlatField {
  static var flat: FlatField { FlatField() }
}

extension Text {
  static func hint(_ text: LocalizedStringKey) -> Text {
    Text(text).foregroundStyle(Color.secondaryInk)
  }
}
