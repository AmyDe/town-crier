import Foundation

/// Routes a URL from `.onOpenURL`: `UniversalLinkParser.parse(_:)` is tried
/// first, and anything it rejects (including the Auth0 callback) is `.other`.
public enum OpenURLRoute: Equatable {
  case universalLink(DeepLink)
  case other(URL)

  public static func resolve(_ url: URL) -> OpenURLRoute {
    if let deepLink = UniversalLinkParser.parse(url) {
      return .universalLink(deepLink)
    }
    return .other(url)
  }
}
