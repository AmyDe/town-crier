import SwiftUI

struct PaymentNotice: View {
  let text: String

  var body: some View {
    Text(verbatim: text)
      .font(TCTypography.body)
      .foregroundStyle(Color.tcTextSecondary)
  }
}
