import OpenDeskKit
import UIKit

final class CursorPicture {
  let layer = CALayer()
  private let picture = CALayer()
  private var shapeId: Int?

  init() {
    layer.isHidden = true
    layer.masksToBounds = true
    layer.zPosition = 1
    layer.addSublayer(picture)
  }

  func draw(_ cursor: DrawnCursor?, over screen: CGRect) {
    layer.isHidden = cursor == nil
    layer.frame = screen
    guard let cursor else {
      shapeId = nil
      return
    }
    if cursor.shape.id != shapeId {
      shapeId = cursor.shape.id
      picture.contents = UIImage(data: cursor.shape.image)?.cgImage
    }
    picture.frame = cursor.frame.offsetBy(dx: -screen.minX, dy: -screen.minY)
  }
}
