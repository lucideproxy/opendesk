import Foundation
import OpenDeskKit
@preconcurrency import WebRTC

extension StreamReport {
  init(_ report: RTCStatisticsReport) {
    self.init()
    let entries = report.statistics
    at = report.timestamp_us / 1_000_000
    if let video = entries.values.first(where: { $0.type == "inbound-rtp" && $0.isVideo }) {
      bytes = video.number("bytesReceived")
      framesDecoded = video.number("framesDecoded")
      decodeSeconds = video.number("totalDecodeTime")
      bufferSeconds = video.number("jitterBufferDelay")
      framesEmitted = video.number("jitterBufferEmittedCount")
      packetsLost = Int(video.number("packetsLost"))
      fps = video.number("framesPerSecond")
      width = Int(video.number("frameWidth"))
      height = Int(video.number("frameHeight"))
    }
    isRelayed = Self.isRelayed(entries)
  }

  private static func isRelayed(_ entries: [String: RTCStatistics]) -> Bool {
    let transport = entries.values.first { $0.type == "transport" }
    guard let pair = transport?.text("selectedCandidatePairId").flatMap({ entries[$0] }) else {
      return false
    }
    return ["localCandidateId", "remoteCandidateId"].contains { key in
      pair.text(key).flatMap { entries[$0] }?.text("candidateType") == "relay"
    }
  }
}

extension RTCStatistics {
  fileprivate var isVideo: Bool { text("kind") == "video" }

  fileprivate func number(_ key: String) -> Double {
    (values[key] as? NSNumber)?.doubleValue ?? 0
  }

  fileprivate func text(_ key: String) -> String? {
    values[key] as? String
  }
}
