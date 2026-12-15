import Foundation
import TownCrierDomain

final class SpyAnonymousApplicationDetailRepository: AnonymousApplicationDetailRepository {
  struct RecordedBySlugRequest: Sendable, Equatable {
    let authoritySlug: String
    let ref: String
    var linkCode: String?
  }

  /// Guards ``fetchApplicationBySlugCalls``: `AnonymousMapViewModel.selectStack(_:)`
  /// calls this spy from several tasks at once, and an unsynchronised append drops entries.
  private let lock = NSLock()

  private var _fetchApplicationBySlugCalls: [RecordedBySlugRequest] = []
  var fetchApplicationBySlugCalls: [RecordedBySlugRequest] {
    lock.withLock { _fetchApplicationBySlugCalls }
  }

  var fetchApplicationBySlugResult: Result<PlanningApplication, Error> = .success(.pendingReview)

  /// Per-`ref` results. When a key matches the requested `ref` it takes
  /// precedence over `fetchApplicationBySlugResult`, so a stacked-cluster
  /// test can return a distinct application per member (and assert ordering
  /// / identities) or make a single member's read throw to prove the
  /// all-or-nothing resilience of `AnonymousMapViewModel.selectStack(_:)`
  /// (mirrors `SpyPlanningApplicationRepository.fetchApplicationResultsById`).
  var fetchApplicationBySlugResultsByRef: [String: Result<PlanningApplication, Error>] = [:]

  func fetchApplication(
    bySlug authoritySlug: String,
    ref: String,
    linkCode: String?
  ) async throws -> PlanningApplication {
    lock.withLock {
      _fetchApplicationBySlugCalls.append(
        RecordedBySlugRequest(authoritySlug: authoritySlug, ref: ref, linkCode: linkCode))
    }
    if let scoped = fetchApplicationBySlugResultsByRef[ref] {
      return try scoped.get()
    }
    return try fetchApplicationBySlugResult.get()
  }
}

extension SpyAnonymousApplicationDetailRepository: @unchecked Sendable {}
