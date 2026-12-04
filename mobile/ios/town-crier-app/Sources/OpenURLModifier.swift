import SwiftUI
import TownCrierData
import TownCrierPresentation

extension View {
  /// Primary entry point for both Auth0 callbacks and Universal Links: in a
  /// SwiftUI-lifecycle app, Universal Links arrive at `.onOpenURL`, not
  /// `.onContinueUserActivity`. A URL that `OpenURLRoute.resolve` rejects falls
  /// through to `AuthCallbackHandler`.
  func handlingOpenURL(coordinator: AppCoordinator) -> some View {
    modifier(OpenURLModifier(coordinator: coordinator))
  }
}

private struct OpenURLModifier: ViewModifier {
  @ObservedObject var coordinator: AppCoordinator

  func body(content: Content) -> some View {
    content
      .onOpenURL { url in
        switch OpenURLRoute.resolve(url) {
        case .universalLink(let deepLink):
          coordinator.handleDeepLink(deepLink)
        case .other(let url):
          AuthCallbackHandler.handle(url: url)
        }
      }
  }
}
