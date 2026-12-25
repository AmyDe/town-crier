import SwiftUI

// App Review 3.1.1 and 3.1.3(b): status only. No link, button or prompt towards buying elsewhere.
struct PaymentNotice: View {
  static let website = "You pay through towncrierapp.uk."

  let text: String

  var body: some View {
    Text(verbatim: text)
      .font(TCTypography.body)
      .foregroundStyle(Color.tcTextSecondary)
  }
}
