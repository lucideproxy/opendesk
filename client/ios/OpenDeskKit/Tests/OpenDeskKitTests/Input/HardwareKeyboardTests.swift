import Testing

@testable import OpenDeskKit

@MainActor
struct HardwareKeyboardTests {
  private let scheduler = ManualScheduler()
  private let output = InputRecorder()
  private let keyboard: HardwareKeyboard

  init() {
    keyboard = HardwareKeyboard(output: output, scheduler: scheduler)
  }

  private func press(_ usage: Int, _ modifiers: ModifierKey...) throws {
    keyboard.press(
      try #require(KeyCode(hidUsage: usage)), flags: KeyboardFlags(modifiers: Set(modifiers)))
  }

  private func lift(_ usage: Int, _ modifiers: ModifierKey...) throws {
    keyboard.lift(
      try #require(KeyCode(hidUsage: usage)), flags: KeyboardFlags(modifiers: Set(modifiers)))
  }

  @Test(arguments: [
    (0x04, "KeyA"), (0x1D, "KeyZ"), (0x1E, "Digit1"), (0x27, "Digit0"), (0x28, "Enter"),
    (0x2D, "Minus"), (0x35, "Backquote"), (0x38, "Slash"), (0x3A, "F1"), (0x45, "F12"),
    (0x4C, "Delete"), (0x4F, "ArrowRight"), (0x52, "ArrowUp"), (0x59, "Numpad1"),
    (0x62, "Numpad0"), (0x64, "IntlBackslash"), (0x68, "F13"), (0x73, "F24"),
    (0xE0, "ControlLeft"), (0xE3, "MetaLeft"), (0xE6, "AltRight"), (0xE7, "MetaRight"),
  ])
  func keysBecomeTheirWebCodes(usage: Int, code: String) {
    #expect(KeyCode(hidUsage: usage)?.rawValue == code)
  }

  @Test func unknownKeysHaveNoCode() {
    #expect(KeyCode(hidUsage: 0) == nil)
    #expect(KeyCode(hidUsage: 0xFFFF) == nil)
  }

  @Test func aHeldKeyRepeatsUntilItIsLifted() throws {
    try press(0x2A)
    scheduler.advance(by: 0.39)
    #expect(output.takeSummary() == ["+Backspace"])
    scheduler.advance(by: 0.1)
    #expect(output.takeSummary() == ["+Backspace", "+Backspace", "+Backspace"])
    try lift(0x2A)
    scheduler.advance(by: 1)
    #expect(output.takeSummary() == ["-Backspace"])
  }

  @Test func modifiersDoNotRepeat() throws {
    try press(0xE1, .shift)
    scheduler.advance(by: 2)
    #expect(output.takeSummary() == ["+ShiftLeft"])
  }

  @Test func theNewestKeyRepeats() throws {
    try press(0x04)
    try press(0x05)
    _ = output.take()
    scheduler.advance(by: 0.41)
    #expect(output.takeSummary() == ["+KeyB"])
  }

  @Test func capsLockIsOneFullPressEachTimeItsLightChanges() throws {
    let caps = try #require(KeyCode(hidUsage: 0x39))
    keyboard.press(caps, flags: KeyboardFlags(isCapsLocked: true))
    keyboard.lift(caps, flags: KeyboardFlags(isCapsLocked: true))
    #expect(output.takeSummary() == ["+CapsLock", "-CapsLock"])
    keyboard.press(caps, flags: KeyboardFlags(isCapsLocked: true))
    keyboard.lift(caps, flags: KeyboardFlags())
    #expect(output.takeSummary() == ["+CapsLock", "-CapsLock"])
  }

  @Test func capsLockIsSentAgainToAHostThatStartsOver() throws {
    let stage = InputStage()
    let key = try #require(KeyCode(hidUsage: 0x04))
    let locked = KeyboardFlags(isCapsLocked: true)
    stage.control.hardwareKeyboard.press(key, flags: locked)
    stage.control.hardwareKeyboard.lift(key, flags: locked)
    #expect(stage.output.takeSummary() == ["+CapsLock", "-CapsLock", "+KeyA", "-KeyA"])
    stage.control.isEnabled = false
    stage.control.startOver()
    stage.control.isEnabled = true
    stage.control.hardwareKeyboard.press(key, flags: locked)
    #expect(stage.output.takeSummary() == ["+CapsLock", "-CapsLock", "+KeyA"])
  }

  @Test func capsLockPressedWhileNothingIsSentIsMadeUpFor() throws {
    let stage = InputStage()
    let caps = try #require(KeyCode(hidUsage: 0x39))
    let key = try #require(KeyCode(hidUsage: 0x04))
    let locked = KeyboardFlags(isCapsLocked: true)
    stage.control.isEnabled = false
    stage.control.hardwareKeyboard.press(caps, flags: locked)
    stage.control.hardwareKeyboard.lift(caps, flags: locked)
    stage.control.isEnabled = true
    stage.control.hardwareKeyboard.press(key, flags: locked)
    #expect(stage.output.takeSummary() == ["+CapsLock", "-CapsLock", "+KeyA"])
  }

  @Test func liftingCommandLetsGoOfTheKeysPressedWithIt() throws {
    try press(0xE1, .shift)
    try press(0xE3, .shift, .command)
    try press(0x06, .shift, .command)
    _ = output.take()
    try lift(0xE3, .shift)
    #expect(output.takeSummary() == ["-KeyC", "-MetaLeft"])
    try lift(0xE1)
    #expect(output.takeSummary() == ["-ShiftLeft"])
  }

  @Test func aModifierWhoseReleaseWasLostIsLetGoBeforeTheNextKey() throws {
    try press(0xE1, .shift)
    try press(0x04)
    #expect(output.takeSummary() == ["+ShiftLeft", "-ShiftLeft", "+KeyA"])
  }
}
