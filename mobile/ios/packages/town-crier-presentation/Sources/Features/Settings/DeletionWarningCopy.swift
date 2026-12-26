import TownCrierDomain

enum DeletionWarningCopy {
  private static let base =
    "This will permanently delete your account and all associated data. This action cannot be undone."
  private static let website =
    "Your website subscription ends straight away, without a refund. If you're due one, email "
    + "support@towncrierapp.uk before you delete."
  private static let websiteLifetime = "You'll lose Pro for life, and we won't refund it."
  private static let appStore =
    "This doesn't cancel your App Store subscription. Cancel it with Apple first, or you'll keep paying."

  static func message(
    for source: SubscriptionSource?,
    autoRenews: Bool,
    hasLiveAppleSubscription: Bool
  ) -> String {
    let warnings: [String] =
      switch source {
      case .stripe: hasLiveAppleSubscription ? [website, appStore] : [website]
      case .stripeLifetime: [websiteLifetime]
      case .apple: autoRenews ? [appStore] : []
      case .appleLifetime, .google, .googleLifetime, .offerCode, .admin, .elsewhere, nil: []
      }
    return ([base] + warnings).joined(separator: "\n\n")
  }
}
