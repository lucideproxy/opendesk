public struct KeyCode: Hashable, Sendable {
  public let rawValue: String

  private init(_ rawValue: String) {
    self.rawValue = rawValue
  }

  public init?(hidUsage: Int) {
    guard let code = Self.byUsage[hidUsage] else { return nil }
    self = code
  }

  public static let enter = KeyCode("Enter")
  public static let escape = KeyCode("Escape")
  public static let backspace = KeyCode("Backspace")
  public static let tab = KeyCode("Tab")
  public static let space = KeyCode("Space")
  public static let capsLock = KeyCode("CapsLock")
  public static let delete = KeyCode("Delete")
  public static let home = KeyCode("Home")
  public static let end = KeyCode("End")
  public static let pageUp = KeyCode("PageUp")
  public static let pageDown = KeyCode("PageDown")
  public static let arrowLeft = KeyCode("ArrowLeft")
  public static let arrowRight = KeyCode("ArrowRight")
  public static let arrowUp = KeyCode("ArrowUp")
  public static let arrowDown = KeyCode("ArrowDown")

  static func letter(_ letter: Character) -> KeyCode {
    KeyCode("Key\(letter.uppercased())")
  }

  private static let byUsage: [Int: KeyCode] = {
    var codes: [Int: KeyCode] = [:]
    for (index, letter) in "ABCDEFGHIJKLMNOPQRSTUVWXYZ".enumerated() {
      codes[0x04 + index] = .letter(letter)
    }
    for (index, digit) in "1234567890".enumerated() {
      codes[0x1E + index] = KeyCode("Digit\(digit)")
      codes[0x59 + index] = KeyCode("Numpad\(digit)")
    }
    for number in 1...12 {
      codes[0x3A + number - 1] = KeyCode("F\(number)")
      codes[0x68 + number - 1] = KeyCode("F\(number + 12)")
    }
    for (usage, name) in named {
      codes[usage] = KeyCode(name)
    }
    return codes
  }()

  private static let named: [Int: String] = [
    0x28: "Enter", 0x29: "Escape", 0x2A: "Backspace", 0x2B: "Tab", 0x2C: "Space",
    0x2D: "Minus", 0x2E: "Equal", 0x2F: "BracketLeft", 0x30: "BracketRight",
    0x31: "Backslash", 0x32: "Backslash", 0x33: "Semicolon", 0x34: "Quote",
    0x35: "Backquote", 0x36: "Comma", 0x37: "Period", 0x38: "Slash", 0x39: "CapsLock",
    0x46: "PrintScreen", 0x47: "ScrollLock", 0x48: "Pause", 0x49: "Insert", 0x4A: "Home",
    0x4B: "PageUp", 0x4C: "Delete", 0x4D: "End", 0x4E: "PageDown", 0x4F: "ArrowRight",
    0x50: "ArrowLeft", 0x51: "ArrowDown", 0x52: "ArrowUp", 0x53: "NumLock",
    0x54: "NumpadDivide", 0x55: "NumpadMultiply", 0x56: "NumpadSubtract", 0x57: "NumpadAdd",
    0x58: "NumpadEnter", 0x63: "NumpadDecimal", 0x64: "IntlBackslash", 0x65: "ContextMenu",
    0x67: "NumpadEqual", 0x75: "Help", 0x85: "NumpadComma", 0x87: "IntlRo", 0x88: "KanaMode",
    0x89: "IntlYen", 0x90: "Lang1", 0x91: "Lang2",
    0xE0: "ControlLeft", 0xE1: "ShiftLeft", 0xE2: "AltLeft", 0xE3: "MetaLeft",
    0xE4: "ControlRight", 0xE5: "ShiftRight", 0xE6: "AltRight", 0xE7: "MetaRight",
  ]
}

public enum ModifierKey: String, Sendable, CaseIterable {
  case control = "Control"
  case option = "Alt"
  case shift = "Shift"
  case command = "Meta"

  public var code: KeyCode {
    switch self {
    case .control: KeyCode(hidUsage: 0xE0)!
    case .shift: KeyCode(hidUsage: 0xE1)!
    case .option: KeyCode(hidUsage: 0xE2)!
    case .command: KeyCode(hidUsage: 0xE3)!
    }
  }

  init?(_ code: KeyCode) {
    guard let family = Self.allCases.first(where: { code.rawValue.hasPrefix($0.rawValue) }),
      ["Left", "Right"].contains(code.rawValue.dropFirst(family.rawValue.count))
    else { return nil }
    self = family
  }
}
