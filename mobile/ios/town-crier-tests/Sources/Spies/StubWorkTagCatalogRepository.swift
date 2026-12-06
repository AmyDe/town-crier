import Foundation
import TownCrierDomain

final class StubWorkTagCatalogRepository: WorkTagCatalogRepository, @unchecked Sendable {
  private(set) var loadCalls: [Bool] = []
  var loadResult: Result<WorkTagCatalog, Error> = .success(.fixture)

  var loadCallCount: Int { loadCalls.count }

  func load(bypassCache: Bool) async throws -> WorkTagCatalog {
    loadCalls.append(bypassCache)
    return try loadResult.get()
  }
}
