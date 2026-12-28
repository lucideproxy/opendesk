import UIKit

enum DeviceName {
  static let kind = UIDevice.current.userInterfaceIdiom == .pad ? "iPad" : "iPhone"
}
