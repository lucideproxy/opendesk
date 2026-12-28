import OpenDeskKit
import QuartzCore

final class DisplayTicker: NSObject, FrameTicker {
  private var link: CADisplayLink?
  private var onFrame: (@MainActor (TimeInterval) -> Void)?

  func start(_ onFrame: @escaping @MainActor (TimeInterval) -> Void) {
    stop()
    self.onFrame = onFrame
    let link = CADisplayLink(target: self, selector: #selector(tick))
    link.preferredFrameRateRange = CAFrameRateRange(minimum: 60, maximum: 120, preferred: 120)
    link.add(to: .main, forMode: .common)
    self.link = link
  }

  func stop() {
    link?.invalidate()
    link = nil
    onFrame = nil
  }

  @objc private func tick(_ link: CADisplayLink) {
    onFrame?(link.timestamp)
  }
}
