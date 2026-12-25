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

  /// How a plan from this source affects what the app can sell.
  public var billing: SubscriptionBilling {
    switch self {
    case .apple, .appleLifetime, .offerCode, .admin: .appStore
    case .stripe: .renewingElsewhere(.website)
    case .google, .elsewhere: .renewingElsewhere(.other)
    case .stripeLifetime, .googleLifetime: .lifetimeElsewhere
    }
  }
}

public enum SubscriptionBilling: Equatable, Sendable {
  /// Nothing beyond what StoreKit reports limits the offer.
  case appStore
  /// A recurring payment is taken outside the App Store.
  case renewingElsewhere(ExternalSeller)
  /// Lifetime access was bought outside the App Store, so there is nothing left to sell.
  case lifetimeElsewhere
}

public enum ExternalSeller: Equatable, Sendable {
  case website
  case other
}
