import Foundation

public enum SocketEnding: Equatable, Sendable {
  case closed(code: Int)
  case refused(status: Int)
  case failed
}

public enum SocketEvent: Equatable, Sendable {
  case text(String)
  case ended(SocketEnding)
}

@MainActor
public protocol SignalingSocket: AnyObject {
  var onEvent: (SocketEvent) -> Void { get set }

  func send(_ text: String)
  func close()
}

@MainActor
final class Signaling {
  private static let accessRemovedCode = 4001

  var onReady: (ServerReady) -> Void = { _ in }
  var onMessage: (ServerMessage) -> Void = { _ in }
  var onClose: (SessionFailure) -> Void = { _ in }

  private let socket: any SignalingSocket
  private let timing: SessionTiming
  private let readyTimer: OneShot
  private let heartbeat: Repeater
  private var isReady = false
  private var isAwaitingAnswer = false
  private var isClosed = false

  init(socket: any SignalingSocket, timing: SessionTiming, scheduler: any Scheduler) {
    self.socket = socket
    self.timing = timing
    readyTimer = OneShot(on: scheduler)
    heartbeat = Repeater(every: timing.pingInterval, on: scheduler)
    socket.onEvent = { [weak self] in self?.receive($0) }
    readyTimer.start(after: timing.readyTimeout) { [weak self] in
      self?.close(because: .serverUnreachable)
    }
  }

  func send(_ message: ViewerMessage) {
    guard !isClosed, let text = try? message.encoded() else { return }
    socket.send(text)
  }

  func close(because failure: SessionFailure = .serverUnreachable) {
    guard !isClosed else { return }
    isClosed = true
    readyTimer.cancel()
    heartbeat.stop()
    socket.close()
    onClose(failure)
  }

  private func receive(_ event: SocketEvent) {
    guard !isClosed else { return }
    switch event {
    case .text(let text):
      isAwaitingAnswer = false
      guard let message = try? ServerMessage(text: text) else { return }
      if case .ready(let ready) = message {
        become(ready)
      } else {
        onMessage(message)
      }
    case .ended(let ending):
      close(because: Self.failure(for: ending))
    }
  }

  private func become(_ ready: ServerReady) {
    guard !isReady else { return }
    isReady = true
    readyTimer.cancel()
    heartbeat.start { [weak self] in self?.beat() }
    onReady(ready)
  }

  private func beat() {
    guard !isAwaitingAnswer else {
      close(because: .serverUnreachable)
      return
    }
    isAwaitingAnswer = true
    socket.send("ping")
  }

  private static func failure(for ending: SocketEnding) -> SessionFailure {
    switch ending {
    case .closed(accessRemovedCode): .accessRemoved
    case .refused(status: 401), .refused(status: 403): .unauthorized
    case .refused(status: 404): .hostUnknown
    case .refused(status: 429): .rateLimited
    case .closed, .refused, .failed: .serverUnreachable
    }
  }
}
