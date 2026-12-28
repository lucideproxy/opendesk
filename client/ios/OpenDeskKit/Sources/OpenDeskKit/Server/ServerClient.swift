import Foundation

@MainActor
public final class ServerClient {
  public let address: ServerAddress
  var onCookiesChange: (CookieJar) -> Void = { _ in }

  private let transport: any HTTPTransport
  private let clock: () -> Date
  private(set) var cookies: CookieJar {
    didSet { if cookies != oldValue { onCookiesChange(cookies) } }
  }

  init(
    address: ServerAddress, cookies: CookieJar = CookieJar(), transport: any HTTPTransport,
    clock: @escaping () -> Date = Date.init
  ) {
    self.address = address
    self.cookies = cookies
    self.transport = transport
    self.clock = clock
  }

  func get<Answer: Decodable>(_ path: String) async throws(ServerFailure) -> Answer {
    try decode(await send("GET", path, body: nil))
  }

  func post<Answer: Decodable>(_ path: String, _ body: some Encodable) async throws(ServerFailure)
    -> Answer
  {
    try decode(await send("POST", path, body: encode(body)))
  }

  func post(_ path: String, _ body: some Encodable) async throws(ServerFailure) {
    _ = try await send("POST", path, body: encode(body))
  }

  func patch<Answer: Decodable>(_ path: String, _ body: some Encodable) async throws(ServerFailure)
    -> Answer
  {
    try decode(await send("PATCH", path, body: encode(body)))
  }

  func delete(_ path: String) async throws(ServerFailure) {
    _ = try await send("DELETE", path, body: nil)
  }

  private func send(_ method: String, _ path: String, body: Data?) async throws(ServerFailure)
    -> Data
  {
    var request = URLRequest(url: address.url(path))
    request.httpMethod = method
    request.httpBody = body
    request.setValue("application/json", forHTTPHeaderField: "Accept")
    if body != nil { request.setValue("application/json", forHTTPHeaderField: "Content-Type") }
    if method != "GET" { request.setValue(address.origin, forHTTPHeaderField: "Origin") }
    request.setValue(cookies.header(at: clock()), forHTTPHeaderField: "Cookie")
    let (data, response) = try await deliver(request)
    cookies.keep(from: response, at: clock())
    guard (200..<300).contains(response.statusCode) else {
      throw ServerFailure(status: response.statusCode, body: data)
    }
    return data
  }

  private func deliver(_ request: URLRequest) async throws(ServerFailure) -> (
    Data, HTTPURLResponse
  ) {
    do {
      return try await transport.send(request)
    } catch {
      throw .unreachable
    }
  }

  private func encode(_ body: some Encodable) throws(ServerFailure) -> Data {
    do {
      return try JSONEncoder().encode(body)
    } catch {
      throw .unreadable
    }
  }

  private func decode<Answer: Decodable>(_ data: Data) throws(ServerFailure) -> Answer {
    let decoder = JSONDecoder()
    decoder.dateDecodingStrategy = .millisecondsSince1970
    do {
      return try decoder.decode(Answer.self, from: data)
    } catch {
      throw .unreadable
    }
  }
}
