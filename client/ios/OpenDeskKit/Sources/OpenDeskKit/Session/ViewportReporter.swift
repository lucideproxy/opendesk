import CoreGraphics
import Foundation

@MainActor
final class ViewportReporter {
  private let settle: TimeInterval
  private let timer: OneShot
  private let send: (Viewport) -> Void
  private var wanted: Viewport?
  private var reported: Viewport?

  init(settle: TimeInterval, scheduler: any Scheduler, send: @escaping (Viewport) -> Void) {
    self.settle = settle
    self.send = send
    timer = OneShot(on: scheduler)
  }

  func change(to size: CGSize) {
    guard let viewport = Viewport(width: Int(size.width), height: Int(size.height)),
      viewport != wanted
    else { return }
    wanted = viewport
    timer.start(after: settle) { [weak self] in self?.report() }
  }

  func startOver() {
    reported = nil
    timer.cancel()
    report()
  }

  func stop() {
    timer.cancel()
  }

  private func report() {
    guard let wanted, wanted != reported else { return }
    reported = wanted
    send(wanted)
  }
}
