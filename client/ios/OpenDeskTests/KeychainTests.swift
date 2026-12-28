import Foundation
import OpenDeskKit
import Testing

struct KeychainTests {
  private let keychain = Keychain(service: "dev.opendesk.test.\(UUID().uuidString)")

  @Test func aSecretIsKeptReplacedAndRemoved() throws {
    defer { try? keychain.remove("account") }
    #expect(try keychain.read("account") == nil)
    try keychain.write(Data("first".utf8), as: "account")
    try keychain.write(Data("second".utf8), as: "account")
    #expect(try keychain.read("account") == Data("second".utf8))
    try keychain.remove("account")
    try keychain.remove("account")
    #expect(try keychain.read("account") == nil)
  }

  @Test func aSecretStaysOnThisDevice() throws {
    let service = "dev.opendesk.test.\(UUID().uuidString)"
    let keychain = Keychain(service: service)
    defer { try? keychain.remove("account") }
    try keychain.write(Data("secret".utf8), as: "account")
    let query: [CFString: Any] = [
      kSecClass: kSecClassGenericPassword, kSecAttrService: service, kSecReturnAttributes: true,
      kSecAttrSynchronizable: kSecAttrSynchronizableAny,
    ]
    var found: CFTypeRef?
    #expect(SecItemCopyMatching(query as CFDictionary, &found) == errSecSuccess)
    let attributes = try #require(found as? [CFString: Any])
    #expect(
      attributes[kSecAttrAccessible] as? String
        == kSecAttrAccessibleWhenUnlockedThisDeviceOnly as String)
    #expect(attributes[kSecAttrSynchronizable] as? Bool != true)
  }
}
