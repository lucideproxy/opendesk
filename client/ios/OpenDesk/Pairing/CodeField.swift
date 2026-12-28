import OpenDeskKit
import SwiftUI

struct CodeField: UIViewRepresentable {
  @Binding var text: String
  let onSubmit: () -> Void

  func makeUIView(context: Context) -> UITextField {
    let field = UITextField()
    field.delegate = context.coordinator
    field.font = .pixel(.code)
    field.adjustsFontForContentSizeCategory = true
    field.adjustsFontSizeToFitWidth = true
    field.minimumFontSize = 12
    field.textColor = .ink
    field.textAlignment = .center
    field.attributedPlaceholder = NSAttributedString(
      string: "XXXXX-XXXXX-XXXXX-XXXXX",
      attributes: [.foregroundColor: UIColor.secondaryInk.withAlphaComponent(0.6)])
    field.accessibilityLabel = "Pairing code"
    field.keyboardType = .asciiCapable
    field.autocapitalizationType = .allCharacters
    field.autocorrectionType = .no
    field.spellCheckingType = .no
    field.returnKeyType = .continue
    field.setContentHuggingPriority(.required, for: .vertical)
    field.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
    field.becomeFirstResponder()
    return field
  }

  func updateUIView(_ field: UITextField, context: Context) {
    context.coordinator.field = self
    if field.text != text { field.text = text }
  }

  func makeCoordinator() -> Coordinator { Coordinator(field: self) }

  final class Coordinator: NSObject, UITextFieldDelegate {
    var field: CodeField

    init(field: CodeField) {
      self.field = field
    }

    func textField(
      _ view: UITextField, shouldChangeCharactersIn range: NSRange, replacementString typed: String
    ) -> Bool {
      let edit = PairingCodeEdit(of: view.text ?? "", replacing: range, with: typed)
      view.text = edit.text
      field.text = edit.text
      if let caret = view.position(from: view.beginningOfDocument, offset: edit.caret) {
        view.selectedTextRange = view.textRange(from: caret, to: caret)
      }
      return false
    }

    func textFieldShouldReturn(_ view: UITextField) -> Bool {
      field.onSubmit()
      return false
    }
  }
}
