import Foundation

struct CookieJar: Codable, Equatable, Sendable {
  private struct Cookie: Codable, Equatable, Sendable {
    let name: String
    let value: String
    let expires: Date?

    func isCurrent(at now: Date) -> Bool { expires.map { $0 > now } ?? true }
  }

  private var cookies: [Cookie] = []

  init() {}

  func header(at now: Date) -> String? {
    let current = cookies.filter { $0.isCurrent(at: now) }
    guard !current.isEmpty else { return nil }
    return current.map { "\($0.name)=\($0.value)" }.joined(separator: "; ")
  }

  mutating func keep(from response: HTTPURLResponse, at now: Date) {
    guard let url = response.url, let header = response.value(forHTTPHeaderField: "Set-Cookie")
    else { return }
    for received in HTTPCookie.cookies(withResponseHeaderFields: ["Set-Cookie": header], for: url) {
      let cookie = Cookie(name: received.name, value: received.value, expires: received.expiresDate)
      cookies.removeAll { $0.name == cookie.name }
      if cookie.isCurrent(at: now), !cookie.value.isEmpty { cookies.append(cookie) }
    }
  }
}
