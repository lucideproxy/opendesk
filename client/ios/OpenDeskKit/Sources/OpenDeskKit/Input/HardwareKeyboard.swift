import Foundation

public struct KeyboardFlags: Equatable, Sendable {
  public let modifiers: Set<ModifierKey>
  public let isCapsLocked: Bool

  public init(modifiers: Set<ModifierKey> = [], isCapsLocked: Bool = false) {
    self.modifiers = modifiers
    self.isCapsLocked = isCapsLocked
  }
}

@MainActor
public final class HardwareKeyboard {
  var isEnabled = true
  private let output: any RemoteInput
  private let repeating: OneShot
  private var held: [KeyCode] = []
  private var isCapsLocked = false

  public init(output: any RemoteInput, scheduler: any Scheduler) {
    self.output = output
    repeating = OneShot(on: scheduler)
  }

  public var isHolding: Bool { !held.isEmpty }

  public func press(_ code: KeyCode, flags: KeyboardFlags) {
    follow(flags, changing: code)
    guard code != .capsLock else { return }
    release(code)
    hold(code)
    if ModifierKey(code) == nil { repeatSoon(code, after: KeyRepeat.delay) }
  }

  public func lift(_ code: KeyCode, flags: KeyboardFlags) {
    follow(flags, changing: code)
    if ModifierKey(code) == .command { releaseKeysThatCommandSwallows() }
    release(code)
  }

  public func forgetHeld() {
    repeating.cancel()
    held.removeAll()
  }

  func startOver() {
    forgetHeld()
    isCapsLocked = false
  }

  private func follow(_ flags: KeyboardFlags, changing: KeyCode) {
    for code in held where code != changing {
      if let modifier = ModifierKey(code), !flags.modifiers.contains(modifier) { release(code) }
    }
    guard isEnabled, flags.isCapsLocked != isCapsLocked else { return }
    isCapsLocked = flags.isCapsLocked
    output.send(.key(.capsLock, isDown: true))
    output.send(.key(.capsLock, isDown: false))
  }

  private func releaseKeysThatCommandSwallows() {
    for code in held where ModifierKey(code) == nil { release(code) }
  }

  private func repeatSoon(_ code: KeyCode, after delay: TimeInterval) {
    repeating.start(after: delay) { [weak self] in
      guard let self, held.contains(code) else { return }
      output.send(.key(code, isDown: true))
      repeatSoon(code, after: KeyRepeat.interval)
    }
  }

  private func hold(_ code: KeyCode) {
    held.append(code)
    output.send(.key(code, isDown: true))
  }

  private func release(_ code: KeyCode) {
    guard let index = held.firstIndex(of: code) else { return }
    held.remove(at: index)
    if held.allSatisfy({ ModifierKey($0) != nil }) { repeating.cancel() }
    output.send(.key(code, isDown: false))
  }
}
