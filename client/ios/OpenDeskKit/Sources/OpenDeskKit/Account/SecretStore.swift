import Foundation
import Security

public protocol SecretStore: Sendable {
  func read(_ name: String) throws(SecretFailure) -> Data?
  func write(_ secret: Data, as name: String) throws(SecretFailure)
  func remove(_ name: String) throws(SecretFailure)
}

public struct SecretFailure: Error, Equatable, Sendable {
  public let status: OSStatus

  public var isLocked: Bool { status == errSecInteractionNotAllowed }
}

public struct Keychain: SecretStore {
  private let service: String

  public init(service: String) {
    self.service = service
  }

  public func read(_ name: String) throws(SecretFailure) -> Data? {
    var query = item(name)
    query[kSecReturnData] = true
    var found: CFTypeRef?
    let status = SecItemCopyMatching(query as CFDictionary, &found)
    if status == errSecItemNotFound { return nil }
    try check(status)
    return found as? Data
  }

  public func write(_ secret: Data, as name: String) throws(SecretFailure) {
    let values: [CFString: Any] = [
      kSecValueData: secret,
      kSecAttrAccessible: kSecAttrAccessibleWhenUnlockedThisDeviceOnly,
    ]
    let status = SecItemUpdate(item(name) as CFDictionary, values as CFDictionary)
    guard status == errSecItemNotFound else {
      try check(status)
      return
    }
    let added = item(name).merging(values) { _, new in new }
    try check(SecItemAdd(added as CFDictionary, nil))
  }

  public func remove(_ name: String) throws(SecretFailure) {
    let status = SecItemDelete(item(name) as CFDictionary)
    if status != errSecItemNotFound { try check(status) }
  }

  private func item(_ name: String) -> [CFString: Any] {
    [
      kSecClass: kSecClassGenericPassword,
      kSecAttrService: service,
      kSecAttrAccount: name,
      kSecAttrSynchronizable: false,
      kSecUseDataProtectionKeychain: true,
    ]
  }

  private func check(_ status: OSStatus) throws(SecretFailure) {
    guard status == errSecSuccess else { throw SecretFailure(status: status) }
  }
}
