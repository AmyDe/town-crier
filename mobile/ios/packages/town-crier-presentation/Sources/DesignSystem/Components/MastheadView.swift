import SwiftUI

/// Top-level screen title: a small-caps wordmark over a double rule.
///
/// Scrollable content rather than a toolbar item. Screens keep
/// `.navigationTitle` for VoiceOver and the back button, and hide the system
/// title with `View.mastheadNavigationBar()`.
public struct MastheadView: View {
  public let title: String

  public init(title: String) {
    self.title = title
  }

  public var body: some View {
    VStack(alignment: .leading, spacing: TCSpacing.extraSmall) {
      Text(title)
        .font(TCTypography.headline)
        .textCase(.uppercase)
        .kerning(2)
        .foregroundStyle(Color.tcTextPrimary)

      VStack(spacing: 2) {
        Rectangle()
          .fill(Color.tcTextPrimary)
          .frame(height: 2)
        Rectangle()
          .fill(Color.tcTextPrimary)
          .frame(height: 1)
      }
    }
    .frame(maxWidth: .infinity, alignment: .leading)
    .accessibilityElement(children: .ignore)
    .accessibilityLabel(title)
    .accessibilityAddTraits(.isHeader)
  }
}
