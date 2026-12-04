import SwiftUI
import TownCrierPresentation

extension View {
  /// Continues a browsing-web activity into `UniversalLinkParser` and
  /// `AppCoordinator.handleDeepLink`. Routes the activity to this app's single
  /// window, because no eligible window is a documented cause of
  /// `.onContinueUserActivity` silently not firing.
  func handlingUniversalLinks(coordinator: AppCoordinator) -> some View {
    modifier(UniversalLinkModifier(coordinator: coordinator))
  }
}

private struct UniversalLinkModifier: ViewModifier {
  @ObservedObject var coordinator: AppCoordinator

  func body(content: Content) -> some View {
    content
      .onContinueUserActivity(NSUserActivityTypeBrowsingWeb) { activity in
        guard let url = activity.webpageURL, let deepLink = UniversalLinkParser.parse(url) else {
          return
        }
        coordinator.handleDeepLink(deepLink)
      }
      // `TownCrierApp` has one `WindowGroup` and no iPad multi-window
      // support, so "prefer and allow everything" is unconditionally safe.
      .handlesExternalEvents(preferring: Set(["*"]), allowing: Set(["*"]))
  }
}
