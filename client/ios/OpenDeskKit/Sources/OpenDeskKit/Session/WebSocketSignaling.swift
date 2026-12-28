import Foundation

@MainActor
public final class WebSocketSignaling: SignalingSocket {
  nonisolated static let application = "opendesk.v1"
  private static let timeout: TimeInterval = 30

  public var onEvent: (SocketEvent) -> Void = { _ in }

  private let session: URLSession
  private let task: URLSessionWebSocketTask
  private var unsent = 0
  private var isClosing = false
  private var isOver = false

  public init(url: URL, grant: String) {
    let watcher = SocketWatcher()
    session = URLSession(
      configuration: .private(timeout: Self.timeout), delegate: watcher, delegateQueue: .main)
    task = session.webSocketTask(with: url, protocols: [Self.application, "auth.\(grant)"])
    task.maximumMessageSize = MessageCoding.maxBytes
    watcher.onEnd = { [weak self] in self?.end($0) }
    task.resume()
    receive()
  }

  isolated deinit {
    if !isClosing, !isOver { session.invalidateAndCancel() }
  }

  public func send(_ text: String) {
    guard !isOver, !isClosing else { return }
    unsent += 1
    Task {
      try? await task.send(.string(text))
      unsent -= 1
      if isClosing, unsent == 0 { finish() }
    }
  }

  public func close() {
    guard !isClosing else { return }
    isClosing = true
    if unsent == 0 { finish() }
  }

  private func receive() {
    Task { [weak self, task] in
      while let message = try? await task.receive() {
        guard let self, !self.isClosing else { return }
        if case .string(let text) = message { self.onEvent(.text(text)) }
      }
    }
  }

  private func finish() {
    task.cancel(with: .normalClosure, reason: nil)
    session.finishTasksAndInvalidate()
  }

  private func end(_ ending: SocketEnding) {
    guard !isOver else { return }
    isOver = true
    session.finishTasksAndInvalidate()
    if !isClosing { onEvent(.ended(ending)) }
  }
}

private final class SocketWatcher: NSObject, URLSessionWebSocketDelegate {
  @MainActor var onEnd: (SocketEnding) -> Void = { _ in }

  func urlSession(
    _ session: URLSession, webSocketTask: URLSessionWebSocketTask,
    didOpenWithProtocol negotiated: String?
  ) {
    guard negotiated != WebSocketSignaling.application else { return }
    webSocketTask.cancel(with: .protocolError, reason: nil)
    end(.failed)
  }

  func urlSession(
    _ session: URLSession, webSocketTask: URLSessionWebSocketTask,
    didCloseWith closeCode: URLSessionWebSocketTask.CloseCode, reason: Data?
  ) {
    end(.closed(code: closeCode.rawValue))
  }

  func urlSession(
    _ session: URLSession, task: URLSessionTask, didCompleteWithError error: (any Error)?
  ) {
    let status = (task.response as? HTTPURLResponse)?.statusCode
    end(status.flatMap { $0 == 101 ? nil : .refused(status: $0) } ?? .failed)
  }

  private func end(_ ending: SocketEnding) {
    MainActor.assumeIsolated { onEnd(ending) }
  }
}
