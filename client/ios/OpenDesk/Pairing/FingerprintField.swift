import SwiftUI

struct FingerprintField: View {
  let fingerprint: String

  var body: some View {
    VStack(alignment: .leading, spacing: 8) {
      Text(fingerprint)
        .font(.pixel(.figure))
        .foregroundStyle(.ink)
        .textSelection(.enabled)
      Text(
        "This \(DeviceName.kind)'s fingerprint. The OpenDesk settings there should show the same one."
      )
      .font(.footnote)
      .foregroundStyle(.secondaryInk)
    }
    .frame(maxWidth: .infinity, alignment: .leading)
    .padding(16)
    .background(.field, in: .rect(cornerRadius: Corner.field))
  }
}
