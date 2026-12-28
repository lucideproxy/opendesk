import Foundation
import Testing

@testable import OpenDeskKit

struct SignalingFixtureTests {
  private struct Invalid: Decodable {
    let name: String
    let to: String
    let message: JSONValue
  }

  private struct Fixture: Decodable {
    let toHost: [JSONValue]
    let toViewer: [JSONValue]
    let invalid: [Invalid]
  }

  private let fixture: Fixture

  init() throws {
    fixture = try Fixtures.read("signaling")
  }

  @Test func everyMessageToTheViewerIsRead() throws {
    let messages = try fixture.toViewer.map { try ServerMessage(text: $0.text) }
    #expect(messages.count == 8)
    guard case .ready(let ready) = messages[0], case .ice(let ice) = messages[2],
      case .candidate(let shared) = messages[4]
    else {
      Issue.record("messages have the wrong types")
      return
    }
    #expect(ready.routes == [.cloudflare, .coturn, .direct])
    #expect(ready.routeTimeoutMs == 4000)
    #expect(messages[1] == .presence(ServerPresence(hostOnline: false)))
    #expect(ice.relayOnly)
    #expect(ice.iceServers.last?.credential == "secret")
    #expect(shared.candidate == nil)
    let session = try #require(Identifier("session_0123456789AB"))
    #expect(messages[5] == .reject(SessionReject(sessionId: session, attempt: 1, code: .busy)))
    #expect(
      messages[6] == .end(SessionEnd(sessionId: session, attempt: 1, code: .accessRemoved)))
    #expect(
      messages[7]
        == .problem(
          ServerProblem(
            code: .routeUnavailable, message: "this route is not available", sessionId: session,
            attempt: 1)))
  }

  @Test func whatTheViewerSendsMatchesTheFixture() throws {
    for json in fixture.toHost where json.string("type")?.hasPrefix("session.") == true {
      let sent = json.without("iceServers", "relayOnly", "browser")
      #expect(try JSONValue(text: Self.message(sent).encoded()) == sent)
    }
  }

  @Test func aMissingCandidateIsSentAsNull() throws {
    let candidate = SessionCandidate(sessionId: .random(), attempt: 1, candidate: nil)
    let sent = try JSONValue(text: ViewerMessage.candidate(candidate).encoded())
    #expect(sent["candidate"] == .null)
  }

  @Test func invalidMessagesToTheViewerAreRefused() throws {
    let invalid = fixture.invalid.filter { $0.to == "viewer" }
    #expect(invalid.count == 5)
    for example in invalid {
      #expect(throws: (any Error).self, "\(example.name)") {
        try ServerMessage(text: example.message.text)
      }
    }
  }

  @Test func whatOnlyAHostMayReceiveIsRefused() throws {
    for json in fixture.toHost where json.string("type")?.hasPrefix("server.re") == true {
      #expect(throws: (any Error).self) { try ServerMessage(text: json.text) }
    }
  }

  @Test func anOversizedMessageIsRefused() {
    let filler = String(repeating: "a", count: MessageCoding.maxBytes)
    #expect(throws: InvalidMessage.self) {
      try ServerMessage(text: #"{"type":"server.presence","hostOnline":true,"x":"\#(filler)"}"#)
    }
  }

  private static func message(_ json: JSONValue) throws -> ViewerMessage {
    let data = Data(try json.text.utf8)
    let decoder = JSONDecoder()
    return switch json.string("type") {
    case "session.request": .request(try decoder.decode(SessionRequest.self, from: data))
    case "session.answer": .answer(try decoder.decode(SessionAnswer.self, from: data))
    case "session.candidate": .candidate(try decoder.decode(SessionCandidate.self, from: data))
    default: .end(try decoder.decode(SessionEnd.self, from: data))
    }
  }
}
