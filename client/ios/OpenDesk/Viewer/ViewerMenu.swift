import OpenDeskKit
import SwiftUI

struct ViewerMenu: View {
  @Bindable var viewer: Viewer
  @Binding var isOpen: Bool

  var body: some View {
    Menu {
      Menu("Quality", systemImage: "sparkles.tv") {
        Picker("Resolution", selection: $viewer.quality.resolution) {
          ForEach(StreamQuality.Resolution.allCases, id: \.self) { Text($0.name).tag($0) }
        }
        .pickerStyle(.menu)
        Picker("Frame rate", selection: $viewer.quality.framesPerSecond) {
          ForEach(StreamQuality.frameRates, id: \.self) { Text("\($0) fps").tag($0) }
        }
        .pickerStyle(.menu)
        Picker("Bitrate", selection: $viewer.quality.megabits) {
          ForEach(StreamQuality.bitrates, id: \.self) { Text("\($0) Mbps").tag($0) }
        }
        .pickerStyle(.menu)
      }
      Toggle("View only", systemImage: "eye", isOn: $viewer.isViewOnly)
      Toggle("Stats", systemImage: "chart.bar", isOn: $viewer.showsStats)
      Button("Reset zoom", systemImage: "arrow.down.right.and.arrow.up.left") {
        viewer.session.control.resetZoom()
      }
      .onAppear { isOpen = true }
      .onDisappear { isOpen = false }
    } label: {
      Image(systemName: "ellipsis").controlFace()
    }
    .menuOrder(.fixed)
    .accessibilityLabel("More")
  }
}

extension Viewer {
  var isViewOnly: Bool {
    get { session.isViewOnly }
    set { session.isViewOnly = newValue }
  }

  var showsStats: Bool {
    get { preferences.showsStats }
    set { preferences.showsStats = newValue }
  }
}

extension StreamQuality.Resolution {
  fileprivate var name: String {
    switch self {
    case .automatic: "Automatic"
    case .uhd: "4K"
    case .qhd: "1440p"
    case .fullHD: "1080p"
    case .hd: "720p"
    }
  }
}
