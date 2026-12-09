/// Asks the OS to register this device with APNs, so domain and data layers can
/// trigger registration without importing UIKit.
public protocol RemoteNotificationRegistering: Sendable {
  /// Requests APNs registration; the result arrives asynchronously via the
  /// AppDelegate remote-notification registration callbacks.
  func registerForRemoteNotifications()
}
