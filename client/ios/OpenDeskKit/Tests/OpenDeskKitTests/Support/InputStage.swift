import CoreGraphics
import Foundation

@testable import OpenDeskKit

@MainActor
final class InputStage {
  let scheduler = ManualScheduler()
  let ticker = ManualTicker()
  let output = InputRecorder()
  let control: RemoteControl
  private(set) var holds = 0

  init(mode: PointerMode = .touch, hostWidth: Double = 800) {
    control = RemoteControl(output: output, ticker: ticker, scheduler: scheduler)
    control.pointerMode = mode
    control.isEnabled = true
    let room = CGRect(x: 0, y: 0, width: 800, height: 600)
    control.layOut(
      picture: CGSize(width: 1600, height: 1200), restingRoom: room, visibleRoom: room)
    control.receive(.cursor(.shape(id: 1, displayWidth: hostWidth)))
    control.onHold = { [weak self] in self?.holds += 1 }
  }

  func touch(_ x: Double, _ y: Double, finger: Int = 1) {
    control.touch(Self.finger(finger, x, y), at: scheduler.now)
  }

  func slide(_ x: Double, _ y: Double, finger: Int = 1) {
    control.slide(Self.finger(finger, x, y), at: scheduler.now)
  }

  func lift(_ x: Double, _ y: Double, finger: Int = 1) {
    control.lift(Self.finger(finger, x, y), at: scheduler.now)
  }

  func tap(_ x: Double, _ y: Double) {
    touch(x, y)
    scheduler.advance(by: 0.05)
    lift(x, y)
  }

  func pinch(from: Double, to: Double) {
    touch(400 - from, 300, finger: 1)
    touch(400 + from, 300, finger: 2)
    slide(400 - to, 300, finger: 1)
    slide(400 + to, 300, finger: 2)
    lift(400 - to, 300, finger: 1)
    slide(100, 100, finger: 2)
    lift(100, 100, finger: 2)
  }

  func flick() {
    touch(400, 300)
    scheduler.advance(by: 0.02)
    slide(400, 250)
    scheduler.advance(by: 0.02)
    slide(400, 200)
    scheduler.advance(by: 0.01)
    lift(400, 200)
  }

  func tick() {
    scheduler.advance(by: 0.016)
    ticker.tick(at: scheduler.now)
  }

  private static func finger(_ id: Int, _ x: Double, _ y: Double) -> Finger {
    Finger(id: id, position: CGPoint(x: x, y: y))
  }
}

func wheels(_ messages: [ControlToHost]) -> [CGVector] {
  messages.compactMap { message in
    if case .wheel(let dx, let dy) = message { CGVector(dx: dx, dy: dy) } else { nil }
  }
}
