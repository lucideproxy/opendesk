import Foundation
import Network
import Testing

@testable import OpenDeskKit

@MainActor
struct WebSocketSignalingTests {
  @Test(.timeLimit(.minutes(1))) func aSocketNobodyKeepsIsClosed() async throws {
    let loopback = NWParameters.tcp
    loopback.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
    let listener = try NWListener(using: loopback)
    let (accepted, accept) = AsyncStream.makeStream(of: NWConnection.self)
    let (ports, open) = AsyncStream.makeStream(of: UInt16.self)
    listener.newConnectionHandler = { accept.yield($0) }
    listener.stateUpdateHandler = { [weak listener] state in
      if state == .ready, let port = listener?.port { open.yield(port.rawValue) }
    }
    listener.start(queue: .main)
    defer { listener.cancel() }
    var portIterator = ports.makeAsyncIterator()
    let port = try #require(await portIterator.next())
    let url = try #require(URL(string: "ws://127.0.0.1:\(port)"))
    var signaling: WebSocketSignaling? = WebSocketSignaling(url: url, grant: "grant")
    var connectionIterator = accepted.makeAsyncIterator()
    let connection = try #require(await connectionIterator.next())
    connection.start(queue: .main)
    defer { connection.cancel() }
    #expect(signaling != nil)
    let dropped = ContinuousClock.now
    signaling = nil
    await Self.waitUntilClosed(connection)
    #expect(ContinuousClock.now - dropped < .seconds(10))
  }

  private static func waitUntilClosed(_ connection: NWConnection) async {
    var isOpen = true
    while isOpen {
      isOpen = await withCheckedContinuation { continuation in
        connection.receive(minimumIncompleteLength: 1, maximumLength: 65_536) {
          _, _, isComplete, error in
          continuation.resume(returning: !isComplete && error == nil)
        }
      }
    }
  }
}
