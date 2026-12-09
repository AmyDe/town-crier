import TownCrierDomain

/// Load state of the work tag catalog in the editor.
public enum WorkTagCatalogState: Equatable, Sendable {
  case loading
  case loaded(WorkTagCatalog)
  case failed
}

/// Stands in when no catalog repository is injected: loading always fails.
public struct UnavailableWorkTagCatalogRepository: WorkTagCatalogRepository {
  public init() {}

  public func load(bypassCache: Bool) async throws -> WorkTagCatalog {
    throw DomainError.unexpected("Trade filters are unavailable")
  }
}
