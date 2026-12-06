import Foundation

/// Split out of `ApplicationListViewModel` for SwiftLint's `file_length` limit.
extension ApplicationListViewModel {

  /// Best-effort refresh of `globalUnreadCount`: swallows errors, never touches `error`/`isLoading`,
  /// and is a no-op when no repository was injected.
  func refreshGlobalUnread() async {
    guard let notificationStateRepository else { return }
    do {
      let state = try await notificationStateRepository.fetchState()
      globalUnreadCount = state.totalUnreadCount
    } catch {
      // Swallow — best-effort background enrichment; a later load retries.
    }
  }
}
