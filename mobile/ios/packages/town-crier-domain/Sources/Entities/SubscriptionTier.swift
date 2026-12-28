/// Subscription level determining feature access.
///
/// `Comparable` orders free < personal < pro, so `max` picks the richer tier
/// when merging sources.
public enum SubscriptionTier: String, Equatable, Hashable, Sendable, Comparable {
  case free
  case personal
  case pro

  // MARK: - Comparable

  private var rank: Int {
    switch self {
    case .free:
      0
    case .personal:
      1
    case .pro:
      2
    }
  }

  public static func < (lhs: SubscriptionTier, rhs: SubscriptionTier) -> Bool {
    lhs.rank < rhs.rank
  }
}
