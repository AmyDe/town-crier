import Foundation
import TownCrierDomain

/// Loads the work tag catalog from `GET /v1/work-tags` and keeps it for the
/// life of the app session.
public final class APIWorkTagCatalogRepository: WorkTagCatalogRepository, Sendable {
  private let apiClient: URLSessionAPIClient
  private let cache = CatalogCache()

  public init(apiClient: URLSessionAPIClient) {
    self.apiClient = apiClient
  }

  public func load(bypassCache: Bool) async throws -> WorkTagCatalog {
    if !bypassCache, let cached = await cache.value {
      return cached
    }
    let response: WorkTagCatalogResponse
    do {
      response = try await apiClient.request(.get("/v1/work-tags"))
    } catch let domainError as DomainError {
      throw domainError
    } catch {
      throw error.toThrowableDomainError()
    }
    let catalog = response.toDomain()
    await cache.store(catalog)
    return catalog
  }
}

private actor CatalogCache {
  private(set) var value: WorkTagCatalog?

  func store(_ catalog: WorkTagCatalog) {
    value = catalog
  }
}

struct WorkTagCatalogResponse: Decodable, Sendable {
  struct Tag: Decodable, Sendable {
    let key: String
    let label: String
  }

  struct Group: Decodable, Sendable {
    let key: String
    let label: String
    let tags: [String]
  }

  let version: Int
  let tags: [Tag]
  let groups: [Group]

  func toDomain() -> WorkTagCatalog {
    WorkTagCatalog(
      version: version,
      tags: tags.map { WorkTag(key: $0.key, label: $0.label) },
      groups: groups.map { WorkTagGroup(key: $0.key, label: $0.label, tags: $0.tags) }
    )
  }
}
