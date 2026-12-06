import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierData

@Suite("APIWatchZoneRepository — work filter wire format")
struct APIWatchZoneRepositoryWorkTagTests {
  // swiftlint:disable:next force_unwrapping
  private let baseURL = URL(string: "https://api-dev.towncrierapp.uk")!

  private func makeSUT() -> (APIWatchZoneRepository, StubHTTPTransport) {
    let authService = SpyAuthenticationService()
    authService.currentSessionResult = .valid
    let transport = StubHTTPTransport()
    transport.responses = [(Data(), httpResponse(url: baseURL, statusCode: 204))]
    let apiClient = URLSessionAPIClient(
      baseURL: baseURL, authService: authService, transport: transport)
    return (APIWatchZoneRepository(apiClient: apiClient), transport)
  }

  private func makeZone(tags: [String] = [], groups: [String] = []) throws -> WatchZone {
    try WatchZone(
      id: WatchZoneId("zone-1"),
      name: "Home",
      centre: Coordinate(latitude: 51.5, longitude: -0.1),
      radiusMetres: 1000,
      workTags: tags,
      workTagGroups: groups
    )
  }

  private func bodyObject(_ transport: StubHTTPTransport) throws -> [String: Any] {
    let data = try #require(transport.requests.first?.httpBody)
    return try #require(try JSONSerialization.jsonObject(with: data) as? [String: Any])
  }

  @Test("save omits both keys when the zone has no filter")
  func saveOmitsEmpty() async throws {
    let (sut, transport) = makeSUT()
    try await sut.save(makeZone())
    let body = try bodyObject(transport)
    #expect(body["workTags"] == nil)
    #expect(body["workTagGroups"] == nil)
  }

  @Test("save includes both keys when the zone has a filter")
  func saveIncludesNonEmpty() async throws {
    let (sut, transport) = makeSUT()
    try await sut.save(makeZone(tags: ["tag_a"], groups: []))
    let body = try bodyObject(transport)
    #expect(body["workTags"] as? [String] == ["tag_a"])
    #expect((body["workTagGroups"] as? [String])?.isEmpty == true)
  }

  @Test("update with .unchanged sends neither key")
  func updateUnchanged() async throws {
    let (sut, transport) = makeSUT()
    try await sut.update(makeZone(tags: ["tag_a"]), workFilter: .unchanged)
    let body = try bodyObject(transport)
    #expect(body["workTags"] == nil)
    #expect(body["workTagGroups"] == nil)
  }

  @Test("update with .set sends both keys")
  func updateSet() async throws {
    let (sut, transport) = makeSUT()
    try await sut.update(makeZone(), workFilter: .set(tags: ["tag_a"], groups: ["group_one"]))
    let body = try bodyObject(transport)
    #expect(body["workTags"] as? [String] == ["tag_a"])
    #expect(body["workTagGroups"] as? [String] == ["group_one"])
  }

  @Test("update with an empty .set sends empty arrays")
  func updateSetEmpty() async throws {
    let (sut, transport) = makeSUT()
    try await sut.update(makeZone(), workFilter: .set(tags: [], groups: []))
    let body = try bodyObject(transport)
    #expect((body["workTags"] as? [String])?.isEmpty == true)
    #expect((body["workTagGroups"] as? [String])?.isEmpty == true)
  }
}
