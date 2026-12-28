struct KeyStroke: Equatable {
  let code: KeyCode
  let isShifted: Bool

  init(_ code: KeyCode, isShifted: Bool = false) {
    self.code = code
    self.isShifted = isShifted
  }

  init?(typing character: Character) {
    if character == " " {
      self.init(.space)
      return
    }
    if character.isASCII, character.isLetter {
      self.init(.letter(character), isShifted: character.isUppercase)
      return
    }
    guard
      let (usage, symbols) = Self.symbols.first(where: { $0.value.contains(character) }),
      let code = KeyCode(hidUsage: usage)
    else { return nil }
    self.init(code, isShifted: symbols.last == character)
  }

  private static let symbols: [Int: String] = [
    0x1E: "1!", 0x1F: "2@", 0x20: "3#", 0x21: "4$", 0x22: "5%", 0x23: "6^", 0x24: "7&",
    0x25: "8*", 0x26: "9(", 0x27: "0)", 0x2D: "-_", 0x2E: "=+", 0x2F: "[{", 0x30: "]}",
    0x31: "\\|", 0x33: ";:", 0x34: "'\"", 0x35: "`~", 0x36: ",<", 0x37: ".>", 0x38: "/?",
  ]
}
