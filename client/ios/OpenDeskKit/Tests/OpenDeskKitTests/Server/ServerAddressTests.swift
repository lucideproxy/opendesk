import Testing

@testable import OpenDeskKit

struct ServerAddressTests {
  @Test(arguments: [
    ("desk.example.com", "https://desk.example.com"),
    ("  HTTPS://Desk.Example.com/  ", "https://desk.example.com"),
    ("https://desk.example.com:443", "https://desk.example.com"),
    ("desk.example.com:8443", "https://desk.example.com:8443"),
    ("http://localhost:3000", "http://localhost:3000"),
    ("http://127.0.0.1:3000/", "http://127.0.0.1:3000"),
    ("http://[::1]:3000", "http://[::1]:3000"),
    ("https://bücher.example", "https://xn--bcher-kva.example"),
  ])
  func addressesBecomeOrigins(typed: String, origin: String) throws {
    #expect(try ServerAddress(typed: typed).origin == origin)
  }

  @Test(arguments: [
    "", "   ", "ftp://desk.example.com", "https://user:pass@desk.example.com",
    "https://desk.example.com/path", "https://desk.example.com?x=1", "https://", "not an address",
  ])
  func otherTextIsRefused(typed: String) {
    #expect(throws: ServerAddress.Problem.notAnAddress) { try ServerAddress(typed: typed) }
  }

  @Test(arguments: [
    "http://desk.example.com", "http://192.168.1.4", "http://127.0.0.1.example.com",
    "http://localhost.example.com", "http://127.1.1.999",
  ])
  func plainHTTPIsOnlyForThisDevice(typed: String) {
    #expect(throws: ServerAddress.Problem.insecure) { try ServerAddress(typed: typed) }
  }

  @Test func signalingUsesTheMatchingSocketScheme() throws {
    let machine = try #require(Identifier("machine_0123456789AB"))
    #expect(
      try ServerAddress(typed: "desk.example.com").signalingURL(for: machine).absoluteString
        == "wss://desk.example.com/api/signal/machine_0123456789AB?role=viewer")
    #expect(
      try ServerAddress(typed: "http://localhost:3000").signalingURL(for: machine).scheme == "ws")
  }

  @Test func theNameIsWhatAPersonWouldType() throws {
    #expect(try ServerAddress(typed: "https://desk.example.com").name == "desk.example.com")
    #expect(try ServerAddress(typed: "http://localhost:3000").name == "localhost:3000")
  }
}
