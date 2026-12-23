import SwiftUI

// App Review 3.1.1 and 3.1.3(b): status only. No link, button or prompt towards web purchase.
struct WebPaymentNotice: View {
  static let text = "You pay through towncrierapp.uk."

  var body: some View {
    Text(verbatim: Self.text)
      .font(TCTypography.body)
      .foregroundStyle(Color.tcTextSecondary)
  }
}
