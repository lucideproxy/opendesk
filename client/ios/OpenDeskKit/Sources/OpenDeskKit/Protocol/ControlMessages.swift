import Foundation

public enum MouseButton: Int, Sendable, CaseIterable {
  case left, middle, right, back, forward
}

public struct PictureLimit: Equatable, Sendable, Codable {
  public var maxWidth: Int
  public var maxHeight: Int
  public var keep: Bool

  public init(maxWidth: Int, maxHeight: Int, keep: Bool) {
    self.maxWidth = maxWidth
    self.maxHeight = maxHeight
    self.keep = keep
  }
}

public struct Viewport: Equatable, Sendable, Codable {
  public static let longestSide = 16_384

  public let width: Int
  public let height: Int

  public init?(width: Int, height: Int) {
    guard width > 0, height > 0 else { return nil }
    self.width = min(width, Self.longestSide)
    self.height = min(height, Self.longestSide)
  }
}

public enum ControlToHost: Equatable, Sendable {
  case key(KeyCode, isDown: Bool)
  case text(TypedCharacters)
  case button(MouseButton, isDown: Bool, at: DisplayPoint?)
  case wheel(dx: Double, dy: Double)
  case release
  case settings(maxKbps: Int, maxFps: Int, size: PictureLimit?)
  case viewport(Viewport)
  case sound(isOn: Bool)
  case ping(id: Int, time: Double)

  public func encoded() throws -> String {
    switch self {
    case .key(let code, let isDown):
      try MessageCoding.encode("key", KeyFields(code: code.rawValue, down: isDown))
    case .text(let characters):
      try MessageCoding.encode("text", ["text": characters.text])
    case .button(let button, let isDown, let point):
      try MessageCoding.encode(
        "button",
        ButtonFields(button: button.rawValue, down: isDown, x: point?.x, y: point?.y))
    case .wheel(let dx, let dy):
      try MessageCoding.encode("wheel", ["dx": dx, "dy": dy])
    case .release:
      try MessageCoding.encode("release", [String: String]())
    case .settings(let maxKbps, let maxFps, let size):
      try MessageCoding.encode(
        "settings", SettingsFields(maxKbps: maxKbps, maxFps: maxFps, size: size))
    case .viewport(let viewport):
      try MessageCoding.encode("viewport", viewport)
    case .sound(let isOn):
      try MessageCoding.encode("sound", ["on": isOn])
    case .ping(let id, let time):
      try MessageCoding.encode("ping", PingFields(id: id, time: time))
    }
  }
}

private struct KeyFields: Encodable {
  let code: String
  let down: Bool
}

private struct ButtonFields: Encodable {
  let button: Int
  let down: Bool
  let x: UInt16?
  let y: UInt16?
}

private struct SettingsFields: Encodable {
  let maxKbps: Int
  let maxFps: Int
  let size: PictureLimit?
}

private struct PingFields: Codable {
  let id: Int
  let time: Double
}

public struct TypedCharacters: Equatable, Sendable {
  public static let longest = 256

  public let text: String

  public init?(_ text: String) {
    let length = text.utf16.count
    guard (1...Self.longest).contains(length) else { return nil }
    guard text.unicodeScalars.allSatisfy({ $0.properties.generalCategory != .control }) else {
      return nil
    }
    self.text = text
  }
}

public struct DisplaySize: Equatable, Sendable, Codable {
  public let width: Int
  public let height: Int

  public init(width: Int, height: Int) {
    self.width = width
    self.height = height
  }
}

public struct HostStats: Equatable, Sendable, Codable {
  public let fps: Double
  public let kbps: Double
  public let encodeMs: Double
}

public struct CursorShape: Equatable, Sendable {
  public let id: Int
  public let width: Double
  public let height: Double
  public let hotspotX: Double
  public let hotspotY: Double
  public let image: Data
}

public enum CursorMode: Equatable, Sendable {
  case shape(id: Int, displayWidth: Double)
  case hidden
  case video
}

public enum ControlFromHost: Equatable, Sendable {
  case display(DisplaySize)
  case pong(id: Int, time: Double)
  case stats(HostStats)
  case notice(NoticeCode)
  case cursorShape(CursorShape)
  case cursor(CursorMode)

  public init(text: String) throws {
    let data = try MessageCoding.checkedData(text)
    switch try MessageCoding.type(of: data) {
    case "display":
      let size: DisplaySize = try MessageCoding.decode(data)
      try require(size.width >= 1 && size.height >= 1, "display")
      self = .display(size)
    case "pong":
      let pong: PingFields = try MessageCoding.decode(data)
      self = .pong(id: pong.id, time: pong.time)
    case "stats":
      self = .stats(try MessageCoding.decode(data))
    case "notice":
      let notice: NoticeFields = try MessageCoding.decode(data)
      self = .notice(notice.code)
    case "cursor-shape":
      let fields: CursorShapeFields = try MessageCoding.decode(data)
      self = .cursorShape(try fields.checked())
    case "cursor":
      let fields: CursorFields = try MessageCoding.decode(data)
      self = .cursor(try fields.checked())
    case let other:
      throw InvalidMessage("unknown type \(other)")
    }
  }
}

private struct NoticeFields: Decodable {
  let code: NoticeCode
}

private let cursorIDs = 0...2_147_483_647

private struct CursorFields: Decodable {
  let mode: String
  let id: Int?
  let displayWidth: Double?

  func checked() throws -> CursorMode {
    switch mode {
    case "hidden": return .hidden
    case "video": return .video
    case "shape":
      guard let id, let displayWidth else { throw InvalidMessage("cursor is incomplete") }
      try require(cursorIDs.contains(id), "id")
      try require((1...65_535).contains(displayWidth), "displayWidth")
      return .shape(id: id, displayWidth: displayWidth)
    default: throw InvalidMessage("unknown cursor mode \(mode)")
    }
  }
}

private struct CursorShapeFields: Decodable {
  static let longestSide = 512.0
  static let mostPixels: UInt32 = 1024

  let id: Int
  let width: Double
  let height: Double
  let hotspotX: Double
  let hotspotY: Double
  let image: String

  func checked() throws -> CursorShape {
    try require(cursorIDs.contains(id), "id")
    for side in [width, height] {
      try require(side > 0 && side <= Self.longestSide, "size")
    }
    for offset in [hotspotX, hotspotY] {
      try require((0...Self.longestSide).contains(offset), "hotspot")
    }
    try require((64...49_152).contains(image.utf8.count), "image")
    guard let png = Data(base64Encoded: image), Self.isSmallPNG(png) else {
      throw InvalidMessage("image is not a small PNG")
    }
    return CursorShape(
      id: id, width: width, height: height, hotspotX: hotspotX, hotspotY: hotspotY, image: png)
  }

  private static func isSmallPNG(_ data: Data) -> Bool {
    let header = [UInt8](data.prefix(24))
    let signature: [UInt8] = [0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A]
    guard header.count == 24, header.starts(with: signature) else { return false }
    guard header[12..<16].elementsEqual(Array("IHDR".utf8)) else { return false }
    return [16, 20].allSatisfy { start in
      let side = header[start..<start + 4].reduce(UInt32(0)) { $0 << 8 | UInt32($1) }
      return (1...mostPixels).contains(side)
    }
  }
}
