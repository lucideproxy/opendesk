import Foundation
import OpenDeskKit
@preconcurrency import WebRTC

struct PeerFailure: Error {}

@MainActor
final class WebRTCPeer: PeerTransport {
  var onEvent: (PeerEvent) -> Void = { _ in }

  private let connection: RTCPeerConnection?
  private let listener: PeerListener
  private var control: RTCDataChannel?
  private var pointer: RTCDataChannel?

  init(
    _ configuration: PeerConfiguration, factory: RTCPeerConnectionFactory, sink: any PictureSink
  ) {
    listener = PeerListener(sink: sink)
    connection = factory.peerConnection(
      with: Self.native(configuration), constraints: Self.noConstraints, delegate: listener)
    listener.onEvent = { [weak self] in self?.onEvent($0) }
    listener.onChannel = { [weak self] in self?.adopt($0) }
  }

  func answer(offer: String) async throws -> String {
    let connection = try open()
    try await connection.setRemoteDescription(RTCSessionDescription(type: .offer, sdp: offer))
    return try await connection.answer(for: Self.noConstraints).sdp
  }

  func apply(answer: String) async throws {
    try await open().setLocalDescription(RTCSessionDescription(type: .answer, sdp: answer))
  }

  func add(_ candidate: IceCandidate?) async throws {
    guard let candidate, !candidate.candidate.isEmpty else { return }
    try await open().add(
      RTCIceCandidate(
        sdp: candidate.candidate, sdpMLineIndex: Int32(candidate.sdpMLineIndex ?? 0),
        sdpMid: candidate.sdpMid))
  }

  func sendControl(_ text: String) {
    guard let control, control.readyState == .open else { return }
    control.sendData(RTCDataBuffer(data: Data(text.utf8), isBinary: false))
  }

  func sendPointer(_ data: Data) {
    guard let pointer, pointer.readyState == .open else { return }
    pointer.sendData(RTCDataBuffer(data: data, isBinary: true))
  }

  func readReport() async -> StreamReport? {
    guard let connection else { return nil }
    return await withCheckedContinuation { continuation in
      connection.statistics { continuation.resume(returning: StreamReport($0)) }
    }
  }

  func close() {
    listener.stop()
    connection?.close()
  }

  private func open() throws -> RTCPeerConnection {
    guard let connection else { throw PeerFailure() }
    return connection
  }

  private func adopt(_ channel: RTCDataChannel) {
    if channel.label == PeerListener.controlLabel { control = channel } else { pointer = channel }
  }

  private static var noConstraints: RTCMediaConstraints {
    RTCMediaConstraints(mandatoryConstraints: nil, optionalConstraints: nil)
  }

  private static func native(_ configuration: PeerConfiguration) -> RTCConfiguration {
    let native = RTCConfiguration()
    native.sdpSemantics = .unifiedPlan
    native.bundlePolicy = .maxBundle
    native.rtcpMuxPolicy = .require
    native.tcpCandidatePolicy = .disabled
    native.iceTransportPolicy = configuration.relayOnly ? .relay : .all
    native.iceServers = configuration.iceServers.filter { !$0.urls.isEmpty }.map {
      RTCIceServer(urlStrings: $0.urls, username: $0.username, credential: $0.credential)
    }
    return native
  }
}
