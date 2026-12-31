import CoreGraphics
import Foundation

@testable import OpenDeskKit

@MainActor
final class InputRecorder: RemoteInput {
  private(set) var messages: [ControlToHost] = []
  private(set) var packets: [PointerPacket] = []

  func send(_ message: ControlToHost) {
    messages.append(message)
  }

  func send(_ packet: PointerPacket) {
    packets.append(packet)
  }

  func take() -> [ControlToHost] {
    defer { messages.removeAll() }
    return messages
  }

  func takeSummary() -> [String] {
    take().map(Self.summary)
  }

  private static func summary(_ message: ControlToHost) -> String {
    switch message {
    case .key(let code, let isDown): "\(isDown ? "+" : "-")\(code.rawValue)"
    case .text(let characters): "\"\(characters.text)\""
    case .button(let button, let isDown, _): "\(isDown ? "+" : "-")\(button)"
    case .wheel: "wheel"
    case .release: "release"
    case .settings: "settings"
    case .viewport: "viewport"
    case .sound: "sound"
    case .ping: "ping"
    }
  }
}

func press(_ codes: String...) -> [String] {
  codes.flatMap { ["+\($0)", "-\($0)"] }
}

@MainActor
func click(_ button: MouseButton, x: UInt16, y: UInt16) -> [ControlToHost] {
  let point = DisplayPoint(x: x, y: y)
  return [
    .button(button, isDown: true, at: point),
    .button(button, isDown: false, at: point),
  ]
}
