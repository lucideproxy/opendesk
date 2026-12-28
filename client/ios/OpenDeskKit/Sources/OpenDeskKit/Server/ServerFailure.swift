import Foundation

public enum ServerFailure: Error, Equatable, Sendable {
  public enum Reason: Equatable, Sendable {
    case badRequest, unauthorized, forbidden, notFound, conflict, expired, rateLimited, other
  }

  case unreachable
  case unreadable
  case refused(Reason, code: String?, message: String?)

  private struct Body: Decodable {
    struct Details: Decodable {
      let code: String?
      let message: String?
    }

    let error: Details?
    let code: String?
    let message: String?
  }

  init(status: Int, body: Data) {
    let body = try? JSONDecoder().decode(Body.self, from: body)
    self = .refused(
      Self.reason(for: status), code: body?.error?.code ?? body?.code,
      message: body?.error?.message ?? body?.message)
  }

  public var reason: Reason? {
    if case .refused(let reason, _, _) = self { reason } else { nil }
  }

  var code: String? {
    if case .refused(_, let code, _) = self { code } else { nil }
  }

  private static func reason(for status: Int) -> Reason {
    switch status {
    case 400: .badRequest
    case 401: .unauthorized
    case 403: .forbidden
    case 404: .notFound
    case 409: .conflict
    case 410: .expired
    case 429: .rateLimited
    default: .other
    }
  }
}
