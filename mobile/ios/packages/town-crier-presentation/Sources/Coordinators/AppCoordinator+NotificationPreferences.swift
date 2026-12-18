import Foundation
import TownCrierDomain

public enum MainTab: Hashable, Sendable {
  case applications
  case saved
  case map
  case zones
}

extension AppCoordinator {
  public func showNotificationPreferences() {
    isNotificationPreferencesPresented = true
  }

  public func makeNotificationPreferencesViewModel() -> NotificationPreferencesViewModel {
    NotificationPreferencesViewModel(
      userProfileRepository: userProfileRepository,
      watchZoneRepository: watchZoneRepository,
      notificationService: notificationService
    )
  }
}
