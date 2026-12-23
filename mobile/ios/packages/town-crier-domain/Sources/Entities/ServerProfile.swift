import Foundation

/// The user's server-side profile as returned by `GET /v1/me`.
///
/// Distinct from `UserProfile` which holds authentication identity info.
/// `ServerProfile` holds the API-managed profile with subscription tier
/// and notification preferences.
public struct ServerProfile: Equatable, Sendable {
  public let userId: String
  public let tier: SubscriptionTier
  public let pushEnabled: Bool
  public let digestDay: DayOfWeek
  public let emailDigestEnabled: Bool
  /// Push notifications for decision updates on saved applications.
  /// Defaults to `true` to match the API's documented opt-out semantics.
  public let savedDecisionPush: Bool
  /// Email notifications for decision updates on saved applications.
  /// Defaults to `true` to match the API's documented opt-out semantics.
  public let savedDecisionEmail: Bool
  /// Nil on the free tier, against an older API, or for a source this build does not know.
  public let subscriptionSource: SubscriptionSource?
  public let subscriptionAutoRenew: Bool
  public let subscriptionPeriodEnd: Date?
  /// Sent with App Store purchases so the server can match them to this account.
  public let appAccountToken: UUID?

  public init(
    userId: String,
    tier: SubscriptionTier,
    pushEnabled: Bool,
    digestDay: DayOfWeek,
    emailDigestEnabled: Bool,
    savedDecisionPush: Bool = true,
    savedDecisionEmail: Bool = true,
    subscriptionSource: SubscriptionSource? = nil,
    subscriptionAutoRenew: Bool = false,
    subscriptionPeriodEnd: Date? = nil,
    appAccountToken: UUID? = nil
  ) {
    self.userId = userId
    self.tier = tier
    self.pushEnabled = pushEnabled
    self.digestDay = digestDay
    self.emailDigestEnabled = emailDigestEnabled
    self.savedDecisionPush = savedDecisionPush
    self.savedDecisionEmail = savedDecisionEmail
    self.subscriptionSource = subscriptionSource
    self.subscriptionAutoRenew = subscriptionAutoRenew
    self.subscriptionPeriodEnd = subscriptionPeriodEnd
    self.appAccountToken = appAccountToken
  }
}
