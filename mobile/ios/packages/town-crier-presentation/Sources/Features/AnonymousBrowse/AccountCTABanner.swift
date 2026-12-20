import SwiftUI

/// Persistent call-to-action pinned above the anonymous map's bottom safe
/// area.
///
/// Copy is a deliberate product/legal decision — do not deviate, and never
/// say "instant": that's a paid-tier word (free accounts get the weekly
/// digest only; instant alerts are a paid, server-enforced entitlement
/// pitched on the wizard's own upsell step, not here).
///
/// A plain notice-card container, NOT the upsell treatment (no amber
/// border/eyebrow): its own `PrimaryButton` is already the screen's one
/// filled-amber container (amber-rationing rule).
public struct AccountCTABanner: View {
  public enum Copy {
    public static let headline = "Want to know when something changes here?"
    public static let subline = "Create a free account and we'll send you alerts for this area."
    public static let createAccount = "Create free account"
    public static let signIn = "Sign in"
  }

  private let onCreateAccount: () -> Void
  private let onSignIn: () -> Void

  public init(onCreateAccount: @escaping () -> Void, onSignIn: @escaping () -> Void) {
    self.onCreateAccount = onCreateAccount
    self.onSignIn = onSignIn
  }

  public var body: some View {
    VStack(alignment: .leading, spacing: TCSpacing.small) {
      Text(Copy.headline)
        .font(TCTypography.headline)
        .foregroundStyle(Color.tcTextPrimary)

      Text(Copy.subline)
        .font(TCTypography.body)
        .foregroundStyle(Color.tcTextSecondary)

      HStack(spacing: TCSpacing.medium) {
        PrimaryButton(Copy.createAccount, action: onCreateAccount)

        Button(Copy.signIn, action: onSignIn)
          .font(TCTypography.bodyEmphasis)
          .foregroundStyle(Color.tcTextSecondary)
      }
    }
    .padding(TCSpacing.medium)
    .background(Color.tcSurface)
    .clipShape(RoundedRectangle(cornerRadius: TCCornerRadius.medium))
    .overlay(
      RoundedRectangle(cornerRadius: TCCornerRadius.medium)
        .strokeBorder(Color.tcBorder, lineWidth: 1)
    )
    .padding(.horizontal, TCSpacing.medium)
    .padding(.bottom, TCSpacing.small)
  }
}

extension View {
  /// Pins ``AccountCTABanner`` above this content's bottom safe area.
  /// Apply INSIDE each tab's content in
  /// `AnonymousMainTabView` — never on the enclosing `TabView` itself.
  ///
  /// `.safeAreaInset(edge: .bottom)` on a `TabView` insets against the
  /// window's bottom edge, drawing the banner over the tab bar and swallowing
  /// taps on the other tabs; on a tab's own content it sits above the tab bar.
  /// It also makes scrollable content reserve space so the last row is not
  /// hidden behind the banner.
  func accountCTABanner(
    onCreateAccount: @escaping () -> Void,
    onSignIn: @escaping () -> Void
  ) -> some View {
    safeAreaInset(edge: .bottom) {
      AccountCTABanner(onCreateAccount: onCreateAccount, onSignIn: onSignIn)
    }
  }
}
