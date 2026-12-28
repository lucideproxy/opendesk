import CoreGraphics
import Testing

@testable import OpenDeskKit

@MainActor
struct LiveSessionTests {
  private let stage: SessionStage

  init() throws {
    stage = try SessionStage()
  }

  private func receive(_ json: [String: JSONValue]) throws {
    stage.peer.onEvent(.control(try JSONValue.object(json).text))
  }

  private func report(at seconds: Double, bytes: Double, frames: Double) -> StreamReport {
    var report = StreamReport()
    report.at = seconds
    report.bytes = bytes
    report.framesDecoded = frames
    report.framesEmitted = frames
    report.decodeSeconds = frames * 0.003
    report.bufferSeconds = frames * 0.005
    report.fps = 60
    report.width = 1206
    report.height = 2340
    return report
  }

  @Test func inputReachesTheHost() async throws {
    try await stage.connect()
    let room = CGRect(x: 0, y: 0, width: 400, height: 800)
    stage.session.control.layOut(
      picture: CGSize(width: 400, height: 800), restingRoom: room, visibleRoom: room)
    let finger = Finger(id: 1, position: CGPoint(x: 200, y: 400))
    stage.session.control.touch(finger, at: 1)
    stage.session.control.lift(finger, at: 1.05)
    #expect(stage.peer.control("button").count == 2)
    stage.session.control.hover(at: CGPoint(x: 100, y: 100))
    #expect(stage.peer.pointer.count == 1)
  }

  @Test func viewOnlySendsNothingButStaysConnected() async throws {
    try await stage.connect()
    stage.session.isViewOnly = true
    stage.session.control.screenKeyboard.press(.escape)
    stage.session.fitMonitor(to: CGSize(width: 100, height: 100))
    stage.scheduler.advance(by: 1)
    #expect(stage.peer.control("key").isEmpty)
    #expect(stage.peer.control("viewport").isEmpty)
    #expect(stage.session.state.isConnected)
    stage.session.isViewOnly = false
    stage.session.control.screenKeyboard.press(.escape)
    #expect(stage.peer.control("key").count == 2)
    #expect(stage.peer.control("viewport").map { $0.integer("width") } == [100])
  }

  @Test func newSettingsAreSentRightAway() async throws {
    try await stage.connect()
    stage.session.settings.maxFps = 120
    stage.session.settings.maxFps = 120
    #expect(stage.peer.control("settings").map { $0.integer("maxFps") } == [60, 120])
  }

  @Test func theScreensSizeIsReportedOnceItRests() async throws {
    stage.session.fitMonitor(to: CGSize(width: 402, height: 780))
    try await stage.connect()
    stage.session.fitMonitor(to: CGSize(width: 500, height: 600))
    stage.scheduler.advance(by: 0.3)
    stage.session.fitMonitor(to: CGSize(width: 780, height: 402))
    stage.scheduler.advance(by: 0.3)
    #expect(stage.peer.control("viewport").count == 1)
    stage.scheduler.advance(by: 0.3)
    stage.session.fitMonitor(to: CGSize(width: 780, height: 402))
    stage.scheduler.advance(by: 1)
    #expect(stage.peer.control("viewport").map { $0.integer("width") } == [402, 780])
  }

  @Test func statsCompareTwoReports() async throws {
    try await stage.connect()
    let ping = try #require(stage.peer.control("ping").first)
    stage.scheduler.advance(by: 0.02)
    try receive(["type": .string("pong"), "id": ping["id"] ?? .null, "time": .number(0)])
    try receive([
      "type": .string("stats"), "fps": .number(60), "kbps": .number(9000),
      "encodeMs": .number(2.5),
    ])
    stage.peer.report = report(at: 10, bytes: 0, frames: 0)
    stage.scheduler.advance(by: 1)
    await stage.settle()
    #expect(stage.session.samples.isEmpty)
    stage.peer.report = report(at: 11, bytes: 1_250_000, frames: 60)
    stage.scheduler.advance(by: 1)
    await stage.settle()
    let sample = try #require(stage.session.samples.first)
    #expect(sample.kbps == 10_000)
    #expect(abs((sample.roundTripMs ?? 0) - 20) < 0.001)
    #expect(abs((sample.decodeMs ?? 0) - 3) < 0.001)
    #expect(abs((sample.bufferMs ?? 0) - 5) < 0.001)
    #expect(sample.encodeMs == 2.5)
  }

  @Test func aDirectRouteThatTurnsOutRelayedIsShownAsRelayed() async throws {
    try await stage.connect()
    for second in 1...2 {
      var relayed = report(at: Double(second), bytes: 0, frames: 0)
      relayed.isRelayed = true
      stage.peer.report = relayed
      stage.scheduler.advance(by: 1)
      await stage.settle()
    }
    #expect(stage.session.state == .connected(.direct, isRelayed: true, canControl: true))
  }

  @Test func noticesStayUntilDismissedAndDoNotReplaceEachOtherWithSizeChanges() async throws {
    try await stage.connect()
    try receive(["type": .string("notice"), "code": .string("input-permission-missing")])
    try receive(["type": .string("notice"), "code": .string("display-changed")])
    #expect(stage.session.notice == .inputPermissionMissing)
    stage.session.dismissNotice()
    #expect(stage.session.notice == nil)
  }
}
