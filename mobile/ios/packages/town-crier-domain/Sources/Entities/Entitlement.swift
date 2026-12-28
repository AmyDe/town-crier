/// A feature entitlement that a subscription tier may grant.
///
/// Must remain in sync with the API's `SubscriptionTier.Entitlements()`.
public enum Entitlement: String, CaseIterable, Sendable, Identifiable {
  case statusChangeAlerts
  case decisionUpdateAlerts
  case hourlyDigestEmails

  public var id: String { rawValue }

  public var displayName: String {
    switch self {
    case .statusChangeAlerts:
      return "Status Change Alerts"
    case .decisionUpdateAlerts:
      return "Decision Update Alerts"
    case .hourlyDigestEmails:
      return "Hourly Digest Emails"
    }
  }

  public var featureDescription: String {
    switch self {
    case .statusChangeAlerts:
      return "Get notified when a planning application in your watch zone changes status."
    case .decisionUpdateAlerts:
      return "Get notified when a decision is made on a planning application near you."
    case .hourlyDigestEmails:
      return "Receive an hourly email digest summarising new planning activity in your watch zones."
    }
  }
}
