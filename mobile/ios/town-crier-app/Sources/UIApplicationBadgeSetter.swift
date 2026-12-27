import TownCrierDomain
import UIKit
import UserNotifications

/// Uses `setBadgeCount` because `applicationIconBadgeNumber` is deprecated.
/// Errors are ignored: the badge sync is best-effort.
struct UIApplicationBadgeSetter: BadgeSetting {
  func setBadge(_ count: Int) {
    let clamped = max(0, count)
    UNUserNotificationCenter.current().setBadgeCount(clamped) { _ in }
  }
}
