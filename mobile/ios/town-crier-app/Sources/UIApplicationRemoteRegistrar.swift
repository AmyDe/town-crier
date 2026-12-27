import TownCrierDomain
import UIKit

struct UIApplicationRemoteRegistrar: RemoteNotificationRegistering {
  func registerForRemoteNotifications() {
    Task { @MainActor in
      UIApplication.shared.registerForRemoteNotifications()
    }
  }
}
