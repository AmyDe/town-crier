import Foundation
import TownCrierDomain

/// Stand-in used when no `SavedApplicationRepository` is injected: loads nothing
/// and ignores writes.
struct UnavailableSavedApplicationRepository: SavedApplicationRepository {
  func save(application: PlanningApplication) async throws {}
  func remove(applicationUid: String) async throws {}
  func loadAll() async throws -> [SavedApplication] { [] }
}
