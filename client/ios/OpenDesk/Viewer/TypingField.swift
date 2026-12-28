import OpenDeskKit
import UIKit

final class TypingField: UITextView, UITextViewDelegate {
  var onEnd: () -> Void = {}
  private let control: RemoteControl

  init(control: RemoteControl) {
    self.control = control
    super.init(frame: CGRect(x: 0, y: 0, width: 1, height: 1), textContainer: nil)
    alpha = 0.02
    textColor = .clear
    tintColor = .clear
    isAccessibilityElement = false
    isScrollEnabled = false
    autocapitalizationType = .none
    autocorrectionType = .no
    spellCheckingType = .no
    smartQuotesType = .no
    smartDashesType = .no
    smartInsertDeleteType = .no
    inlinePredictionType = .no
    writingToolsBehavior = .none
    keyboardAppearance = .dark
    inputAssistantItem.leadingBarButtonGroups = []
    inputAssistantItem.trailingBarButtonGroups = []
    delegate = self
    startOver()
    control.screenKeyboard.onStartOver = { [weak self] in self?.startOver() }
  }

  required init?(coder: NSCoder) { nil }

  func textViewDidBeginEditing(_ textView: UITextView) {
    control.screenKeyboard.startOver()
  }

  func textViewDidChange(_ textView: UITextView) {
    control.screenKeyboard.textChanged(to: text, isComposing: markedTextRange != nil)
  }

  func textViewDidEndEditing(_ textView: UITextView) {
    onEnd()
  }

  override func pressesBegan(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
    let unknown = presses.filter { !control.hardwareKeyboard.press($0) }
    if !unknown.isEmpty { super.pressesBegan(unknown, with: event) }
  }

  override func pressesEnded(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
    let unknown = presses.filter { !control.hardwareKeyboard.lift($0) }
    if !unknown.isEmpty { super.pressesEnded(unknown, with: event) }
  }

  private func startOver() {
    text = ScreenKeyboard.padding
    selectedRange = NSRange(location: text.utf16.count, length: 0)
  }
}
