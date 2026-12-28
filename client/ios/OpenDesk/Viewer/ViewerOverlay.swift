import OpenDeskKit
import SwiftUI

struct ViewerOverlay: View {
  let viewer: Viewer
  @Binding var isTyping: Bool
  let isLive: Bool
  let onLeave: () -> Void

  var body: some View {
    ZStack {
      VStack(alignment: .leading, spacing: 12) {
        if isLive, viewer.preferences.showsStats {
          StatsPanel(samples: viewer.session.samples, route: viewer.session.state.route)
        }
        if let notice = viewer.session.notice?.text(for: viewer.machine.name) {
          NoticeBar(text: notice) { viewer.session.dismissNotice() }
        }
        Spacer(minLength: 0)
      }
      .padding(12)
      .frame(maxWidth: .infinity, alignment: .leading)
      ViewerControls(viewer: viewer, isTyping: $isTyping, isLive: isLive, onLeave: onLeave)
    }
    .animation(.smooth(duration: 0.25), value: viewer.preferences.showsStats)
    .animation(.smooth(duration: 0.25), value: viewer.session.notice)
  }
}

extension NoticeCode {
  fileprivate func text(for name: String) -> String? {
    switch self {
    case .screenPermissionMissing:
      "\(name) hasn't allowed screen recording, so there may be no picture. Allow it there."
    case .inputPermissionMissing:
      "\(name) hasn't allowed control, so clicks and keys do nothing. Allow it there."
    case .displayChanged: nil
    }
  }
}
