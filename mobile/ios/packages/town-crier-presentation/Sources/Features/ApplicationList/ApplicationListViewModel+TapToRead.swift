import Foundation
import TownCrierDomain

extension ApplicationListViewModel {

  /// Optimistically clears the row's unread badge before the request completes; a later fetch
  /// reconciles a failure (ADR 0035).
  func markReadOnOpen(_ id: PlanningApplicationId) {
    guard let notificationStateRepository,
      let index = applications.firstIndex(where: { $0.id == id }),
      applications[index].latestUnreadEvent != nil,
      let authorityId = Int(id.authority)
    else {
      return
    }
    let applicationUid = id.name
    applications[index] = applications[index].withLatestUnreadEvent(nil)
    // Without this the OS app-icon badge only catches up on the next foreground sync.
    globalUnreadCount = max(0, globalUnreadCount - 1)
    badgeSetter?.setBadge(globalUnreadCount)
    pendingMarkRead = Task { [weak self] in
      do {
        try await notificationStateRepository.markApplicationRead(
          applicationUid: applicationUid,
          authorityId: authorityId
        )
      } catch {
        // Swallow — optimistic UI; a later fetch reconciles (ADR 0035).
        _ = self
      }
    }
  }

  /// Test-only: await the most recent tap-to-read mark-read.
  public func waitForPendingMarkRead() async {
    await pendingMarkRead?.value
  }
}
