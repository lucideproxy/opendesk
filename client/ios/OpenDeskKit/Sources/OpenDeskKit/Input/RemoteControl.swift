import CoreGraphics
import Foundation

public enum PointerMode: String, CaseIterable, Sendable {
  case touch, trackpad
}

public struct DrawnCursor: Equatable, Sendable {
  public let shape: CursorShape
  public let frame: CGRect
}

@MainActor
public final class RemoteControl: GestureTarget {
  static let settleDelay: TimeInterval = 0.4
  static let followMargin: CGFloat = 72
  static let smallestTrackpadCursor: CGFloat = 0.7

  public let pointer: RemotePointer
  public let screenKeyboard: ScreenKeyboard
  public let hardwareKeyboard: HardwareKeyboard
  public private(set) var placement = PicturePlacement()
  public var onChange: () -> Void = {}
  public var onHold: () -> Void = {}

  private let gate: InputGate
  private let scheduler: any Scheduler
  private var tracker = CursorTracker()
  private var touches: TouchGestures!
  private var trackpad: TrackpadGestures!
  private var looking: LookGestures!
  private var wheel: Glide!
  private var movedAt: TimeInterval = -.infinity
  private var picture: CGSize = .zero
  private var restingRoom: CGRect = .zero
  private var visibleRoom: CGRect = .zero

  public init(output: any RemoteInput, ticker: any FrameTicker, scheduler: any Scheduler) {
    gate = InputGate(output: output)
    self.scheduler = scheduler
    pointer = RemotePointer(output: gate)
    screenKeyboard = ScreenKeyboard(output: gate, scheduler: scheduler)
    hardwareKeyboard = HardwareKeyboard(output: gate, scheduler: scheduler)
    touches = TouchGestures(
      pointer: pointer, target: self, ticker: ticker, scheduler: scheduler)
    trackpad = TrackpadGestures(
      pointer: pointer, target: self, ticker: ticker, scheduler: scheduler)
    looking = LookGestures(target: self)
    hardwareKeyboard.isEnabled = false
    wheel = Glide(ticker: ticker) { [weak self] in self?.turnWheel(by: $0) }
  }

  public var isEnabled: Bool {
    get { gate.isOpen }
    set {
      guard newValue != gate.isOpen else { return }
      release()
      gate.isOpen = newValue
      hardwareKeyboard.isEnabled = newValue
      onChange()
    }
  }

  public var pointerMode = PointerMode.touch {
    didSet { if oldValue != pointerMode { release() } }
  }

  private var gestures: any FingerGestures {
    guard isEnabled else { return looking }
    return pointerMode == .touch ? touches : trackpad
  }

  public var cursor: CGPoint { pointer.position ?? CGPoint(x: 0.5, y: 0.5) }

  public var drawnCursor: DrawnCursor? {
    guard let shape = tracker.shape, let displayWidth = tracker.displayWidth, !placement.isEmpty,
      let position = pointer.position
    else { return nil }
    let natural = placement.frame.width / displayWidth
    let isAimedWithFinger = isEnabled && pointerMode == .trackpad
    let scale = isAimedWithFinger ? max(natural, Self.smallestTrackpadCursor) : natural
    let point = placement.point(at: position)
    return DrawnCursor(
      shape: shape,
      frame: CGRect(
        x: point.x - shape.hotspotX * scale, y: point.y - shape.hotspotY * scale,
        width: shape.width * scale, height: shape.height * scale))
  }

  public func startOver() {
    release()
    hardwareKeyboard.startOver()
    tracker = CursorTracker()
    onChange()
  }

  public func receive(_ message: ControlFromHost) {
    switch message {
    case .cursorShape(let shape): tracker.remember(shape)
    case .cursor(let mode):
      tracker.show(mode)
      onChange()
    case .display, .pong, .stats, .notice: break
    }
  }

  public func receive(_ packet: PointerPacket) {
    guard let position = tracker.follow(packet) else { return }
    let isMovedHere = scheduler.now - movedAt < Self.settleDelay || pointer.isHolding
    guard !isMovedHere else { return }
    pointer.assume(position)
    onChange()
  }

  public func layOut(picture: CGSize, restingRoom: CGRect, visibleRoom: CGRect) {
    self.picture = picture
    self.restingRoom = restingRoom
    self.visibleRoom = visibleRoom
    placement.fit(picture, into: restingRoom, visible: visibleRoom)
    if isEnabled, visibleRoom != restingRoom {
      placement.reveal(cursor, margin: Self.followMargin)
    }
    onChange()
  }

  public func resetZoom() {
    placement.resetScale()
    onChange()
  }

  public func touch(_ finger: Finger, at time: TimeInterval) {
    wheel.stop()
    gestures.touch(finger, at: time)
  }

  public func slide(_ finger: Finger, at time: TimeInterval) {
    gestures.slide(finger, at: time)
  }

  public func lift(_ finger: Finger, at time: TimeInterval) {
    gestures.lift(finger, at: time)
  }

  public func hover(at point: CGPoint) {
    guard isEnabled else { return }
    gestures.stopGliding()
    movedAt = scheduler.now
    pointer.move(to: placement.fraction(at: point))
    onChange()
  }

  public func press(_ button: MouseButton, at point: CGPoint) {
    guard isEnabled else { return }
    gestures.stopGliding()
    movedAt = scheduler.now
    pointer.press(button, at: placement.fraction(at: point))
    onChange()
  }

  public func release(_ button: MouseButton, at point: CGPoint) {
    guard isEnabled else { return }
    movedAt = scheduler.now
    pointer.release(button, at: placement.fraction(at: point))
    onChange()
  }

  public func turnWheel(by delta: CGVector) {
    guard delta != .zero else { return }
    gate.send(.wheel(dx: delta.dx, dy: delta.dy))
  }

  public func swipeWheel(by delta: CGVector, at time: TimeInterval) {
    wheel.follow(delta, at: time)
  }

  public func letGoOfWheel(at time: TimeInterval) {
    wheel.letGo(at: time)
  }

  public func stopWheel() {
    wheel.stop()
  }

  public func release() {
    wheel.stop()
    let everyGesture: [any FingerGestures] = [touches, trackpad, looking]
    for gestures in everyGesture { gestures.cancel() }
    let isHolding =
      pointer.isHolding || hardwareKeyboard.isHolding || screenKeyboard.isHolding
    pointer.forgetHeld()
    hardwareKeyboard.forgetHeld()
    screenKeyboard.forgetHeld()
    screenKeyboard.letGoOfModifiers()
    if isHolding { gate.send(.release) }
  }

  func pinch(from before: FingerPair, to after: FingerPair) {
    placement.pinch(from: before, to: after)
    onChange()
  }

  func pan(by delta: CGVector) {
    placement.pan(by: delta)
    onChange()
  }

  func moveCursor(to fraction: CGPoint) {
    movedAt = scheduler.now
    pointer.move(to: fraction)
    if pointerMode == .trackpad { placement.reveal(cursor, margin: Self.followMargin) }
    onChange()
  }

  func scroll(by delta: CGVector) {
    guard placement.frame.width > 0 else { return }
    let hostWidth = tracker.displayWidth ?? picture.width
    let scale = hostWidth / placement.frame.width
    turnWheel(by: CGVector(dx: delta.dx * scale, dy: delta.dy * scale))
  }

  func confirmHold() {
    onHold()
  }
}

@MainActor
private final class InputGate: RemoteInput {
  var isOpen = false
  private weak var output: (any RemoteInput)?

  init(output: any RemoteInput) {
    self.output = output
  }

  func send(_ message: ControlToHost) {
    if isOpen { output?.send(message) }
  }

  func send(_ packet: PointerPacket) {
    if isOpen { output?.send(packet) }
  }
}
