import Foundation
import OpenDeskKit
@preconcurrency import WebRTC

final class PeerListener: NSObject, @unchecked Sendable {
  static let controlLabel = "control"
  static let pointerLabel = "pointer"

  @MainActor var onEvent: (PeerEvent) -> Void = { _ in }
  @MainActor var onChannel: (RTCDataChannel) -> Void = { _ in }

  private let renderer: PictureRenderer
  private let lock = NSLock()
  private var adopted: [String: RTCDataChannel] = [:]
  private var isControlOpen = false
  private var track: RTCVideoTrack?
  private var isStopped = false

  init(sink: any PictureSink) {
    renderer = PictureRenderer(sink: sink)
  }

  func stop() {
    let track = lock.withLock {
      isStopped = true
      defer { self.track = nil }
      return self.track
    }
    track?.remove(renderer)
  }

  private func post(_ event: PeerEvent) {
    onMain { $0.onEvent(event) }
  }

  private func onMain(_ work: @escaping @MainActor @Sendable (PeerListener) -> Void) {
    DispatchQueue.main.async { [weak self] in
      guard let self, !lock.withLock({ self.isStopped }) else { return }
      MainActor.assumeIsolated { work(self) }
    }
  }

  private func watch(_ track: RTCVideoTrack) {
    let isNew = lock.withLock {
      guard self.track == nil, !isStopped else { return false }
      self.track = track
      return true
    }
    if isNew { track.add(renderer) }
  }

  private func announceControl(_ channel: RTCDataChannel) {
    let isNews = lock.withLock {
      guard adopted[Self.controlLabel] === channel else { return false }
      switch channel.readyState {
      case .open where !isControlOpen:
        isControlOpen = true
        return true
      case .closed:
        return true
      default:
        return false
      }
    }
    if isNews { post(channel.readyState == .closed ? .controlClosed : .controlOpened) }
  }
}

extension PeerListener: RTCPeerConnectionDelegate {
  func peerConnection(
    _ peerConnection: RTCPeerConnection, didChange newState: RTCPeerConnectionState
  ) {
    switch newState {
    case .new, .connecting: post(.state(.connecting))
    case .connected: post(.state(.connected))
    case .disconnected: post(.state(.disconnected))
    case .failed: post(.state(.failed))
    case .closed: post(.state(.closed))
    @unknown default: break
    }
  }

  func peerConnection(
    _ peerConnection: RTCPeerConnection, didGenerate candidate: RTCIceCandidate
  ) {
    guard !candidate.sdp.isEmpty else { return }
    post(
      .candidate(
        IceCandidate(
          candidate: candidate.sdp, sdpMid: candidate.sdpMid,
          sdpMLineIndex: Int(candidate.sdpMLineIndex))))
  }

  func peerConnection(
    _ peerConnection: RTCPeerConnection, didChange newState: RTCIceGatheringState
  ) {
    if newState == .complete { post(.candidate(nil)) }
  }

  func peerConnection(
    _ peerConnection: RTCPeerConnection, didAdd rtpReceiver: RTCRtpReceiver,
    streams mediaStreams: [RTCMediaStream]
  ) {
    if let track = rtpReceiver.track as? RTCVideoTrack { watch(track) }
  }

  func peerConnection(_ peerConnection: RTCPeerConnection, didOpen dataChannel: RTCDataChannel) {
    let isWanted = lock.withLock {
      guard [Self.controlLabel, Self.pointerLabel].contains(dataChannel.label),
        adopted[dataChannel.label] == nil
      else { return false }
      adopted[dataChannel.label] = dataChannel
      return true
    }
    guard isWanted else { return }
    onMain { $0.onChannel(dataChannel) }
    dataChannel.delegate = self
    announceControl(dataChannel)
  }

  func peerConnection(
    _ peerConnection: RTCPeerConnection, didChange stateChanged: RTCSignalingState
  ) {}
  func peerConnection(_ peerConnection: RTCPeerConnection, didAdd stream: RTCMediaStream) {}
  func peerConnection(_ peerConnection: RTCPeerConnection, didRemove stream: RTCMediaStream) {}
  func peerConnectionShouldNegotiate(_ peerConnection: RTCPeerConnection) {}
  func peerConnection(
    _ peerConnection: RTCPeerConnection, didChange newState: RTCIceConnectionState
  ) {}
  func peerConnection(
    _ peerConnection: RTCPeerConnection, didRemove candidates: [RTCIceCandidate]
  ) {}
}

extension PeerListener: RTCDataChannelDelegate {
  func dataChannelDidChangeState(_ dataChannel: RTCDataChannel) {
    announceControl(dataChannel)
  }

  func dataChannel(
    _ dataChannel: RTCDataChannel, didReceiveMessageWith buffer: RTCDataBuffer
  ) {
    let data = buffer.data
    if dataChannel.label == Self.pointerLabel {
      if buffer.isBinary { post(.pointer(data)) }
    } else if !buffer.isBinary {
      post(.control(String(decoding: data, as: UTF8.self)))
    }
  }
}

private final class PictureRenderer: NSObject, RTCVideoRenderer {
  private let sink: any PictureSink

  init(sink: any PictureSink) {
    self.sink = sink
  }

  func setSize(_ size: CGSize) {}

  func renderFrame(_ frame: RTCVideoFrame?) {
    guard let buffer = frame?.buffer as? RTCCVPixelBuffer else { return }
    sink.show(VideoPicture(pixels: buffer.pixelBuffer))
  }
}
