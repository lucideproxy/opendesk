import OpenDeskKit
import UIKit

extension HardwareKeyboard {
  func press(_ press: UIPress) -> Bool {
    guard let key = press.key, let code = KeyCode(hidUsage: key.keyCode.rawValue) else {
      return false
    }
    self.press(code, flags: KeyboardFlags(key.modifierFlags))
    return true
  }

  func lift(_ press: UIPress) -> Bool {
    guard let key = press.key, let code = KeyCode(hidUsage: key.keyCode.rawValue) else {
      return false
    }
    lift(code, flags: KeyboardFlags(key.modifierFlags))
    return true
  }
}

extension KeyboardFlags {
  init(_ flags: UIKeyModifierFlags) {
    var modifiers: Set<ModifierKey> = []
    if flags.contains(.control) { modifiers.insert(.control) }
    if flags.contains(.alternate) { modifiers.insert(.option) }
    if flags.contains(.shift) { modifiers.insert(.shift) }
    if flags.contains(.command) { modifiers.insert(.command) }
    self.init(modifiers: modifiers, isCapsLocked: flags.contains(.alphaShift))
  }
}
