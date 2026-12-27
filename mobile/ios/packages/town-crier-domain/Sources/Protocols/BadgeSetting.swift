/// Sets the app icon badge without the domain and presentation layers importing UIKit.
public protocol BadgeSetting: Sendable {
  /// Sets the application icon badge to `count`. Negative values are
  /// implementation-defined; conforming types should clamp to zero.
  func setBadge(_ count: Int)
}
