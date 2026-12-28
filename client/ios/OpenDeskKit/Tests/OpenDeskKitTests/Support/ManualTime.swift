import Foundation

@testable import OpenDeskKit

@MainActor
final class ManualScheduler: Scheduler {
  private struct Job {
    let id: Int
    let due: TimeInterval
    let action: @MainActor () -> Void
  }

  private(set) var now: TimeInterval = 1000
  private var jobs: [Job] = []
  private var lastID = 0

  var date: Date { Date(timeIntervalSince1970: 1_798_000_000 + now) }

  func schedule(after delay: TimeInterval, _ action: @escaping @MainActor () -> Void) -> Scheduled {
    lastID += 1
    let id = lastID
    jobs.append(Job(id: id, due: now + delay, action: action))
    return Scheduled { [weak self] in self?.jobs.removeAll { $0.id == id } }
  }

  func advance(by seconds: TimeInterval) {
    let end = now + seconds
    while let next = jobs.filter({ $0.due <= end }).min(by: { ($0.due, $0.id) < ($1.due, $1.id) }) {
      now = max(now, next.due)
      jobs.removeAll { $0.id == next.id }
      next.action()
    }
    now = end
  }
}

@MainActor
final class ManualTicker: FrameTicker {
  private var onFrame: (@MainActor (TimeInterval) -> Void)?

  var isRunning: Bool { onFrame != nil }

  func start(_ onFrame: @escaping @MainActor (TimeInterval) -> Void) {
    self.onFrame = onFrame
  }

  func stop() {
    onFrame = nil
  }

  func tick(at time: TimeInterval) {
    onFrame?(time)
  }
}
