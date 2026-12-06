/// Loads the server's work tag catalog.
public protocol WorkTagCatalogRepository: Sendable {
  /// Returns the catalog. A cached copy is used unless `bypassCache` is true.
  func load(bypassCache: Bool) async throws -> WorkTagCatalog
}

extension WorkTagCatalogRepository {
  public func load() async throws -> WorkTagCatalog {
    try await load(bypassCache: false)
  }
}
