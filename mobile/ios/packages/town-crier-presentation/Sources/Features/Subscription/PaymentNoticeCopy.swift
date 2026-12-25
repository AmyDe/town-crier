import TownCrierDomain

// App Review 3.1.1 and 3.1.3(b): status only. No link, button or prompt towards buying elsewhere.
// 2.3.10: never name another platform.
enum PaymentNoticeCopy {
  static let website = "You pay through towncrierapp.uk."

  static func text(for source: SubscriptionSource?) -> String? {
    guard case .renewingElsewhere(let seller) = source?.billing else { return nil }
    switch seller {
    case .website: return website
    case .other: return "You pay for this plan somewhere else. It is managed there."
    }
  }
}
