import Foundation
import Observation

@MainActor
@Observable
public final class ScreenKeyboard {
  public static let padding = String(repeating: " ", count: 32)
  static let longestDraft = 400

  public private(set) var modifiers: Set<ModifierKey> = []
  @ObservationIgnored public var onStartOver: () -> Void = {}
  @ObservationIgnored private let output: any RemoteInput
  @ObservationIgnored private let repeating: OneShot
  @ObservationIgnored private var draft = padding
  @ObservationIgnored private var held: [KeyCode] = []

  public init(output: any RemoteInput, scheduler: any Scheduler) {
    self.output = output
    repeating = OneShot(on: scheduler)
  }

  public var isHolding: Bool { !held.isEmpty }

  public func toggle(_ modifier: ModifierKey) {
    modifiers.formSymmetricDifference([modifier])
  }

  public func press(_ code: KeyCode) {
    hold(code)
    letGo()
  }

  public func hold(_ code: KeyCode) {
    letGo()
    held = chord(for: KeyStroke(code))
    for code in held { output.send(.key(code, isDown: true)) }
    repeatSoon(code, after: KeyRepeat.delay)
  }

  public func letGo() {
    guard isHolding else { return }
    for code in held.reversed() { output.send(.key(code, isDown: false)) }
    forgetHeld()
    letGoOfModifiers()
    startOver()
  }

  public func forgetHeld() {
    repeating.cancel()
    held = []
  }

  public func startOver() {
    draft = Self.padding
    onStartOver()
  }

  public func letGoOfModifiers() {
    if !modifiers.isEmpty { modifiers = [] }
  }

  public func textChanged(to value: String, isComposing: Bool) {
    let change = TextChange(from: draft, to: value)
    draft = value
    let paddingLost = min(max(Self.padding.count - change.kept, 0), change.removed)
    let deletions = paddingLost > 0 ? change.removed - paddingLost + 1 : change.removed
    for _ in 0..<deletions { stroke(KeyStroke(.backspace)) }
    type(change.added)
    let isWornOut = change.kept < Self.padding.count / 2 || value.count > Self.longestDraft
    if !isComposing, isWornOut || change.added.contains(where: \.isNewline) { startOver() }
  }

  private func type(_ text: String) {
    if !modifiers.isEmpty, text.count == 1, let chord = text.first.flatMap(KeyStroke.init(typing:))
    {
      stroke(chord)
      startOver()
      return
    }
    let lines = text.split(omittingEmptySubsequences: false, whereSeparator: \.isNewline)
    for (index, line) in lines.enumerated() {
      if index > 0 { stroke(KeyStroke(.enter)) }
      if line == " " {
        stroke(KeyStroke(.space))
        continue
      }
      for characters in TypedCharacters.split(String(line)) {
        output.send(.text(characters))
        letGoOfModifiers()
      }
    }
  }

  private func stroke(_ stroke: KeyStroke) {
    let chord = chord(for: stroke)
    for code in chord { output.send(.key(code, isDown: true)) }
    for code in chord.reversed() { output.send(.key(code, isDown: false)) }
    letGoOfModifiers()
  }

  private func chord(for stroke: KeyStroke) -> [KeyCode] {
    var pressed = ModifierKey.allCases.filter(modifiers.contains)
    if stroke.isShifted, !pressed.contains(.shift) { pressed.append(.shift) }
    return pressed.map(\.code) + [stroke.code]
  }

  private func repeatSoon(_ code: KeyCode, after delay: TimeInterval) {
    repeating.start(after: delay) { [weak self] in
      guard let self, held.contains(code) else { return }
      output.send(.key(code, isDown: true))
      repeatSoon(code, after: KeyRepeat.interval)
    }
  }
}
