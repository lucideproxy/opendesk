import Foundation
import Testing

@testable import OpenDeskKit

struct PointerFixtureTests {
  private struct Fixture: Decodable {
    struct Example: Decodable {
      let packet: JSONValue
      let hex: String
    }

    struct Ordering: Decodable {
      let sequence: UInt32
      let last: UInt32
      let newer: Bool
    }

    let packets: [Example]
    let invalid: [String]
    let ordering: [Ordering]
  }

  private let fixture: Fixture

  init() throws {
    fixture = try Fixtures.read("pointer")
  }

  @Test func packetsMatchTheirBytes() throws {
    for example in fixture.packets {
      let packet = try #require(Self.packet(example.packet))
      let bytes = try #require(Data(hex: example.hex))
      #expect(packet.encoded == bytes)
      #expect(PointerPacket(bytes) == packet)
    }
  }

  @Test func invalidPacketsAreRefused() throws {
    for hex in fixture.invalid {
      #expect(PointerPacket(try #require(Data(hex: hex))) == nil, "\(hex)")
    }
  }

  @Test func orderSurvivesTheCounterWrappingAround() {
    for example in fixture.ordering {
      #expect(PointerPacket.isNewer(example.sequence, than: example.last) == example.newer)
    }
  }

  private static func packet(_ json: JSONValue) -> PointerPacket? {
    guard let sequence = json.number("sequence").map({ UInt32($0) }) else { return nil }
    if let x = json.integer("x"), let y = json.integer("y") {
      return .absolute(sequence: sequence, DisplayPoint(x: UInt16(x), y: UInt16(y)))
    }
    guard let x = json.integer("totalX"), let y = json.integer("totalY") else { return nil }
    return .relative(sequence: sequence, totalX: Int32(x), totalY: Int32(y))
  }
}

extension Data {
  init?(hex: String) {
    let digits = Array(hex)
    let bytes = stride(from: 0, to: digits.count, by: 2).map { index in
      UInt8(String(digits[index..<index + 2]), radix: 16)
    }
    guard !bytes.contains(nil) else { return nil }
    self.init(bytes.compactMap(\.self))
  }
}
