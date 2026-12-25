/// Where the user's paid plan comes from, as reported by `GET /v1/me`.
public enum SubscriptionSource: String, Equatable, Sendable {
  case apple
  case appleLifetime = "apple_lifetime"
  case google
  case googleLifetime = "google_lifetime"
  case stripe
  case stripeLifetime = "stripe_lifetime"
  case offerCode = "offer_code"
  case admin
  /// A source that this build does not know.
  case elsewhere

  /// Never fails: an unrecognised value is `elsewhere`, so the user is not sold a second plan.
  public init(wireValue: String) {
    self = SubscriptionSource(rawValue: wireValue) ?? .elsewhere
  }
}
