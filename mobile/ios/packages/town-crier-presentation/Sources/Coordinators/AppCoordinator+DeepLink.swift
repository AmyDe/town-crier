import Foundation
import TownCrierDomain

extension AppCoordinator {
  /// Routes a parsed ``DeepLink`` to the appropriate presentation. Used by
  /// both the push-notification delegate and the Universal Links handler.
  public func handleDeepLink(_ deepLink: DeepLink) {
    deepLinkError = nil
    // swift-format-ignore: UseLetInEveryBoundCaseVariable
    switch deepLink {
    case .applicationDetail(let id):
      // Switch tabs first: the hoisted detail sheet modifier must be in scope
      // when SwiftUI sees the `detailApplication` mutation, or the sheet never presents.
      selectedTab = .applications
      // Opening from a push or deep link is the instant-alert payoff, so it
      // records a review-prompt signal; browsing the in-app list does not.
      reviewPromptTracker?.record(.openedAlert)
      showApplicationDetail(id)
    case .applicationsList:
      selectedTab = .applications
    case let .shareApplication(authoritySlug, ref, linkCode):
      // No review-prompt signal: arriving from a shared web link is not the
      // instant-alert payoff.
      selectedTab = .applications
      showApplicationDetail(bySlug: authoritySlug, ref: ref, linkCode: linkCode)
    }
  }
}
