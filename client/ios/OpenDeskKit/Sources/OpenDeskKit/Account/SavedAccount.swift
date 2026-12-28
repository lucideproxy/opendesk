import Foundation

struct SavedAccount: Codable, Equatable, Sendable {
  let server: ServerAddress
  var cookies: CookieJar
  var login: Login
  let deviceSeed: Data
  var hostKeys: [String: PublicKey] = [:]
}

@MainActor
struct AccountVault {
  private static let item = "account"

  private let secrets: any SecretStore

  init(secrets: any SecretStore) {
    self.secrets = secrets
  }

  func load() throws(SecretFailure) -> SavedAccount? {
    guard let data = try secrets.read(Self.item) else { return nil }
    return try? JSONDecoder().decode(SavedAccount.self, from: data)
  }

  func save(_ account: SavedAccount) throws(SecretFailure) {
    guard let data = try? JSONEncoder().encode(account) else { return }
    try secrets.write(data, as: Self.item)
  }

  func clear() throws(SecretFailure) {
    try secrets.remove(Self.item)
  }
}
