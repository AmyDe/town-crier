/// Where the user's paid plan comes from, as reported by `GET /v1/me`.
public enum SubscriptionSource: String, Equatable, Sendable {
  case apple
  case appleLifetime = "apple_lifetime"
  case stripe
  case stripeLifetime = "stripe_lifetime"
  case offerCode = "offer_code"
  case admin
}
