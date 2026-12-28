import Testing

@testable import OpenDeskKit

@MainActor
struct ScreenKeyboardTests {
  @MainActor
  private final class Field {
    var text = ScreenKeyboard.padding
  }

  private let scheduler = ManualScheduler()
  private let output = InputRecorder()
  private let keyboard: ScreenKeyboard
  private let field = Field()

  init() {
    keyboard = ScreenKeyboard(output: output, scheduler: scheduler)
    keyboard.onStartOver = { [field] in field.text = ScreenKeyboard.padding }
  }

  private func edit(isComposing: Bool = false, _ change: (inout String) -> Void) {
    change(&field.text)
    keyboard.textChanged(to: field.text, isComposing: isComposing)
  }

  private func write(_ text: String) {
    edit { $0 += text }
  }

  private func erase(_ count: Int = 1) {
    edit { $0.removeLast(count) }
  }

  @Test func whatTheKeyboardInsertsIsSentAsText() {
    write("h")
    write("ey 👋🏽")
    #expect(output.takeSummary() == ["\"h\"", "\"ey 👋🏽\""])
  }

  @Test func spaceNewLineAndBackspaceAreKeys() {
    write(" ")
    write("a\nb")
    erase()
    #expect(
      output.takeSummary()
        == press("Space") + ["\"a\""] + press("Enter") + ["\"b\""] + press("Backspace"))
  }

  @Test func backspaceWorksBeforeAnythingWasTypedHoweverOften() {
    for _ in 0..<80 { erase() }
    #expect(output.takeSummary().count { $0 == "+Backspace" } == 80)
  }

  @Test func aCorrectedWordIsReplayed() {
    edit(isComposing: true) { $0 += "teh" }
    edit(isComposing: true) { $0 = $0.dropLast(2) + "he" }
    #expect(
      output.takeSummary()
        == ["\"teh\""] + press("Backspace", "Backspace") + ["\"he\""])
  }

  @Test func anEmojiTakesOneBackspace() {
    write("👨‍👩‍👧")
    erase()
    #expect(output.takeSummary() == ["\"👨‍👩‍👧\""] + press("Backspace"))
  }

  @Test func aModifierAppliesToTheNextKeyOnly() {
    keyboard.toggle(.command)
    #expect(keyboard.modifiers == [.command])
    write("c")
    write("c")
    #expect(
      output.takeSummary() == ["+MetaLeft"] + press("KeyC") + ["-MetaLeft", "\"c\""])
    #expect(keyboard.modifiers.isEmpty)
  }

  @Test func aModifierIsSpentByAWholeWordToo() {
    keyboard.toggle(.command)
    write("hello")
    write("q")
    #expect(output.takeSummary() == ["\"hello\"", "\"q\""])
    #expect(keyboard.modifiers.isEmpty)
  }

  @Test func modifiersCombineAndSymbolsBringTheirShift() {
    keyboard.toggle(.command)
    keyboard.toggle(.option)
    keyboard.toggle(.option)
    write("?")
    keyboard.toggle(.option)
    keyboard.press(.arrowLeft)
    #expect(
      output.takeSummary()
        == ["+MetaLeft", "+ShiftLeft"] + press("Slash") + ["-ShiftLeft", "-MetaLeft"]
        + ["+AltLeft"] + press("ArrowLeft") + ["-AltLeft"])
  }

  @Test func aHeldKeyRepeatsWithItsModifierUntilItIsLetGo() {
    keyboard.toggle(.shift)
    keyboard.hold(.arrowRight)
    scheduler.advance(by: 0.39)
    #expect(output.takeSummary() == ["+ShiftLeft", "+ArrowRight"])
    scheduler.advance(by: 0.1)
    #expect(output.takeSummary() == ["+ArrowRight", "+ArrowRight", "+ArrowRight"])
    keyboard.letGo()
    scheduler.advance(by: 1)
    #expect(output.takeSummary() == ["-ArrowRight", "-ShiftLeft"])
    #expect(keyboard.modifiers.isEmpty)
  }

  @Test func onlyOneKeyIsHeldAtATime() {
    keyboard.hold(.arrowUp)
    keyboard.hold(.arrowDown)
    scheduler.advance(by: 0.41)
    keyboard.letGo()
    keyboard.letGo()
    #expect(
      output.takeSummary()
        == press("ArrowUp") + ["+ArrowDown", "+ArrowDown", "-ArrowDown"])
  }

  @Test func longTextIsSplitAndControlCharactersAreDropped() {
    let long = String(repeating: "a", count: 255)
    #expect(TypedCharacters.split("\(long)👋\u{7}b").map(\.text) == [long, "👋b"])
    #expect(TypedCharacters.split("\u{7}").isEmpty)
  }
}
