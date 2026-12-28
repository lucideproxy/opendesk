import Foundation

public struct SessionStats: Equatable, Sendable {
  public let isRelayed: Bool
  public let roundTripMs: Double?
  public let fps: Double
  public let kbps: Double
  public let packetsLost: Int
  public let bufferMs: Double?
  public let decodeMs: Double?
  public let encodeMs: Double?
  public let width: Int
  public let height: Int
}

@MainActor
final class StatsMonitor {
  private static let mostOutstanding = 10

  private let scheduler: any Scheduler
  private let repeater: Repeater
  private let send: (ControlToHost) -> Void
  private let read: () async -> StreamReport?
  private let publish: (SessionStats) -> Void
  private var outstanding: [Int: TimeInterval] = [:]
  private var nextPing = 1
  private var roundTripMs: Double?
  private var encodeMs: Double?
  private var previous: StreamReport?
  private var isStopped = false

  init(
    interval: TimeInterval, scheduler: any Scheduler, send: @escaping (ControlToHost) -> Void,
    read: @escaping () async -> StreamReport?, publish: @escaping (SessionStats) -> Void
  ) {
    self.scheduler = scheduler
    self.send = send
    self.read = read
    self.publish = publish
    repeater = Repeater(every: interval, on: scheduler)
    ping()
    repeater.start { [weak self] in self?.sample() }
  }

  func receive(_ message: ControlFromHost) {
    switch message {
    case .pong(let id, _):
      guard let startedAt = outstanding.removeValue(forKey: id) else { return }
      roundTripMs = (scheduler.now - startedAt) * 1000
    case .stats(let stats):
      encodeMs = stats.encodeMs
    case .display, .notice, .cursorShape, .cursor:
      break
    }
  }

  func stop() {
    isStopped = true
    repeater.stop()
  }

  private func ping() {
    let now = scheduler.now
    outstanding[nextPing] = now
    outstanding[nextPing - Self.mostOutstanding] = nil
    send(.ping(id: nextPing, time: now * 1000))
    nextPing += 1
  }

  private func sample() {
    ping()
    Task {
      guard let report = await read(), !isStopped else { return }
      take(report)
    }
  }

  private func take(_ report: StreamReport) {
    let before = previous
    previous = report
    guard let before, report.at > before.at else { return }
    publish(
      SessionStats(
        isRelayed: report.isRelayed, roundTripMs: roundTripMs, fps: report.fps,
        kbps: (report.bytes - before.bytes) * 8 / 1000 / (report.at - before.at),
        packetsLost: report.packetsLost,
        bufferMs: Self.millisecondsPerFrame(
          report.bufferSeconds - before.bufferSeconds, report.framesEmitted - before.framesEmitted),
        decodeMs: Self.millisecondsPerFrame(
          report.decodeSeconds - before.decodeSeconds, report.framesDecoded - before.framesDecoded),
        encodeMs: encodeMs, width: report.width, height: report.height))
  }

  private static func millisecondsPerFrame(_ seconds: Double, _ frames: Double) -> Double? {
    frames > 0 ? seconds * 1000 / frames : nil
  }
}
