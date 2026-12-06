import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierData

@Suite("APIWorkTagCatalogRepository")
struct APIWorkTagCatalogRepositoryTests {
  // swiftlint:disable:next force_unwrapping
  private let baseURL = URL(string: "https://api-dev.towncrierapp.uk")!

  private func makeSUT(responseCount: Int = 2) -> (APIWorkTagCatalogRepository, StubHTTPTransport) {
    let authService = SpyAuthenticationService()
    authService.currentSessionResult = .valid
    let transport = StubHTTPTransport()
    transport.responses = (0..<responseCount).map { _ in
      (Data(WorkTagCatalog.fixtureJSON.utf8), httpResponse(url: baseURL, statusCode: 200))
    }
    let apiClient = URLSessionAPIClient(
      baseURL: baseURL, authService: authService, transport: transport)
    return (APIWorkTagCatalogRepository(apiClient: apiClient), transport)
  }

  @Test("load decodes the catalog from GET /v1/work-tags")
  func loadDecodes() async throws {
    let (sut, transport) = makeSUT()
    let catalog = try await sut.load()
    #expect(catalog == WorkTagCatalog.fixture)
    #expect(catalog.tags.map(\.key) == ["tag_a", "tag_b", "tag_c", "tag_d"])
    #expect(catalog.groups.first?.tags == ["tag_a", "tag_b"])
    #expect(transport.requests.first?.url?.path == "/v1/work-tags")
    #expect(transport.requests.first?.httpMethod == "GET")
  }

  @Test("a second load makes no second request")
  func secondLoadUsesCache() async throws {
    let (sut, transport) = makeSUT()
    _ = try await sut.load()
    _ = try await sut.load()
    #expect(transport.requests.count == 1)
  }

  @Test("load with bypassCache refetches")
  func bypassRefetches() async throws {
    let (sut, transport) = makeSUT()
    _ = try await sut.load()
    _ = try await sut.load(bypassCache: true)
    #expect(transport.requests.count == 2)
  }

  @Test("a failed load is not cached")
  func failureNotCached() async throws {
    let (sut, transport) = makeSUT(responseCount: 0)
    await #expect(throws: (any Error).self) { try await sut.load() }
    transport.responses = [
      (Data(WorkTagCatalog.fixtureJSON.utf8), httpResponse(url: baseURL, statusCode: 200))
    ]
    _ = try await sut.load()
    #expect(transport.requests.count == 2)
  }
}
