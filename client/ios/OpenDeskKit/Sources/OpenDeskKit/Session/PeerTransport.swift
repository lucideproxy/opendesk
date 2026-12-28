import Foundation

public enum TransportState: Sendable {
  case connecting, connected, disconnected, failed, closed
}

public enum PeerEvent: Sendable {
  case state(TransportState)
  case candidate(IceCandidate?)
  case controlOpened
  case controlClosed
  case control(String)
  case pointer(Data)
}

public struct PeerConfiguration: Equatable, Sendable {
  public let iceServers: [IceServer]
  public let relayOnly: Bool

  public init(iceServers: [IceServer], relayOnly: Bool) {
    self.iceServers = iceServers
    self.relayOnly = relayOnly
  }
}

public struct StreamReport: Equatable, Sendable {
  public var at: TimeInterval = 0
  public var bytes = 0.0
  public var framesDecoded = 0.0
  public var decodeSeconds = 0.0
  public var bufferSeconds = 0.0
  public var framesEmitted = 0.0
  public var packetsLost = 0
  public var fps = 0.0
  public var width = 0
  public var height = 0
  public var isRelayed = false

  public init() {}
}

@MainActor
public protocol PeerTransport: AnyObject {
  var onEvent: (PeerEvent) -> Void { get set }

  func answer(offer: String) async throws -> String
  func apply(answer: String) async throws
  func add(_ candidate: IceCandidate?) async throws
  func sendControl(_ text: String)
  func sendPointer(_ data: Data)
  func readReport() async -> StreamReport?
  func close()
}
