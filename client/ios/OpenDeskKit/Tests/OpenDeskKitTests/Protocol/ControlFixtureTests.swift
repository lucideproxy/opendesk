import Foundation
import Testing

@testable import OpenDeskKit

struct ControlFixtureTests {
  private struct Fixture: Decodable {
    let fromViewer: [JSONValue]
    let fromHost: [JSONValue]
    let invalidFromHost: [JSONValue]
  }

  private let fixture: Fixture

  init() throws {
    fixture = try Fixtures.read("control")
  }

  @Test func everyMessageToTheHostIsWrittenAsTheFixtureSays() throws {
    #expect(fixture.fromViewer.count == 12)
    for expected in fixture.fromViewer {
      let message = try #require(Self.message(expected), "\(expected)")
      #expect(try JSONValue(text: message.encoded()) == expected)
    }
  }

  @Test func everyMessageFromTheHostIsRead() throws {
    let messages = try fixture.fromHost.map { try ControlFromHost(text: $0.text) }
    #expect(messages.count == 8)
    #expect(messages[0] == .display(DisplaySize(width: 1920, height: 1080)))
    #expect(messages[1] == .pong(id: 7, time: 1234.5))
    #expect(messages[3] == .notice(.screenPermissionMissing))
    guard case .cursorShape(let shape) = messages[4] else {
      Issue.record("not a cursor shape")
      return
    }
    #expect([shape.width, shape.height, shape.hotspotX, shape.hotspotY] == [17, 23, 4, 4.5])
    #expect(shape.image.starts(with: [0x89, 0x50]))
    #expect(messages[5] == .cursor(.shape(id: 3, displayWidth: 1512)))
    #expect(messages[6] == .cursor(.hidden))
    #expect(messages[7] == .cursor(.video))
  }

  @Test func invalidMessagesFromTheHostAreRefused() throws {
    for message in fixture.invalidFromHost {
      #expect(throws: (any Error).self, "\(message)") {
        try ControlFromHost(text: message.text)
      }
    }
  }

  @Test func textThatTheHostWouldRefuseCannotBeBuilt() {
    #expect(TypedCharacters("") == nil)
    #expect(TypedCharacters("a\nb") == nil)
    #expect(TypedCharacters(String(repeating: "a", count: 257)) == nil)
    #expect(TypedCharacters(String(repeating: "👋", count: 128)) != nil)
    #expect(TypedCharacters(String(repeating: "👋", count: 129)) == nil)
  }

  @Test func aViewportStaysInsideTheProtocolsLimits() {
    #expect(Viewport(width: 0, height: 10) == nil)
    #expect(Viewport(width: 20_000, height: 844) == Viewport(width: 16_384, height: 844))
  }

  private static func message(_ json: JSONValue) -> ControlToHost? {
    switch json.string("type") {
    case "key":
      guard let name = json.string("code"), let code = KeyCode.named(name) else { return nil }
      return .key(code, isDown: json.bool("down") == true)
    case "text":
      return json.string("text").flatMap(TypedCharacters.init).map { .text($0) }
    case "button":
      guard let button = json.integer("button").flatMap(MouseButton.init) else { return nil }
      let point = json.integer("x").flatMap { x in
        json.integer("y").map { DisplayPoint(x: UInt16(x), y: UInt16($0)) }
      }
      return .button(button, isDown: json.bool("down") == true, at: point)
    case "wheel":
      return .wheel(dx: json.number("dx") ?? .nan, dy: json.number("dy") ?? .nan)
    case "release":
      return .release
    case "settings":
      let size = json["size"].flatMap { size -> PictureLimit? in
        guard let width = size.integer("maxWidth"), let height = size.integer("maxHeight") else {
          return nil
        }
        return PictureLimit(maxWidth: width, maxHeight: height, keep: size.bool("keep") == true)
      }
      return .settings(
        maxKbps: json.integer("maxKbps") ?? 0, maxFps: json.integer("maxFps") ?? 0, size: size)
    case "viewport":
      return Viewport(width: json.integer("width") ?? 0, height: json.integer("height") ?? 0)
        .map { .viewport($0) }
    case "sound":
      return json.bool("on").map { .sound(isOn: $0) }
    case "ping":
      return .ping(id: json.integer("id") ?? 0, time: json.number("time") ?? 0)
    default:
      return nil
    }
  }
}

extension KeyCode {
  static func named(_ name: String) -> KeyCode? {
    (0...0xFF).lazy.compactMap(KeyCode.init(hidUsage:)).first { $0.rawValue == name }
  }
}
