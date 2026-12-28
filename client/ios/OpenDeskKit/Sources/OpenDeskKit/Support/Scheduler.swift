import Foundation

@MainActor
public protocol Scheduler: AnyObject {
  var now: TimeInterval { get }
  var date: Date { get }

  func schedule(after delay: TimeInterval, _ action: @escaping @MainActor () -> Void) -> Scheduled
}

@MainActor
public final class Scheduled {
  private var onCancel: (() -> Void)?

  public init(onCancel: @escaping () -> Void) {
    self.onCancel = onCancel
  }

  public func cancel() {
    onCancel?()
    onCancel = nil
  }
}

@MainActor
public final class SystemScheduler: Scheduler {
  public init() {}

  public var now: TimeInterval { ProcessInfo.processInfo.systemUptime }

  public var date: Date { Date() }

  public func schedule(after delay: TimeInterval, _ action: @escaping @MainActor () -> Void)
    -> Scheduled
  {
    let timer = Timer(timeInterval: delay, repeats: false) { _ in
      MainActor.assumeIsolated(action)
    }
    RunLoop.main.add(timer, forMode: .common)
    return Scheduled { timer.invalidate() }
  }
}

@MainActor
public final class OneShot {
  private let scheduler: any Scheduler
  private var pending: Scheduled?

  public init(on scheduler: any Scheduler) {
    self.scheduler = scheduler
  }

  public var isPending: Bool { pending != nil }

  public func start(after delay: TimeInterval, _ action: @escaping @MainActor () -> Void) {
    cancel()
    pending = scheduler.schedule(after: delay) { [weak self] in
      self?.pending = nil
      action()
    }
  }

  public func cancel() {
    pending?.cancel()
    pending = nil
  }
}

@MainActor
public final class Repeater {
  private let timer: OneShot
  private let interval: TimeInterval

  public init(every interval: TimeInterval, on scheduler: any Scheduler) {
    self.interval = interval
    timer = OneShot(on: scheduler)
  }

  public func start(_ action: @escaping @MainActor () -> Void) {
    timer.start(after: interval) { [weak self] in
      action()
      guard let self, !self.isStopped else { return }
      start(action)
    }
    isStopped = false
  }

  public func stop() {
    isStopped = true
    timer.cancel()
  }

  private var isStopped = true
}
