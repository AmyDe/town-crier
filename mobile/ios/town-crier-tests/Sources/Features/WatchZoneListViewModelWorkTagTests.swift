import Foundation
import Testing

@testable import TownCrierDomain
@testable import TownCrierPresentation

@MainActor
@Suite("WatchZoneListViewModel — application filters line")
struct WatchZoneListViewModelWorkTagTests {
  private let catalogStub = StubWorkTagCatalogRepository()

  private func makeViewModel(tier: SubscriptionTier) -> WatchZoneListViewModel {
    WatchZoneListViewModel(
      repository: SpyWatchZoneRepository(),
      featureGate: FeatureGate(tier: tier),
      catalogRepository: catalogStub
    )
  }

  private func zone(tags: [String] = [], groups: [String] = []) throws -> WatchZone {
    try WatchZone(
      name: "Home",
      centre: .cambridge,
      radiusMetres: 1000,
      workTags: tags,
      workTagGroups: groups
    )
  }

  @Test func lineIsNilWithoutFilter() async throws {
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    #expect(sut.workFilterLine(for: try zone()) == nil)
  }

  @Test func lineShowsSummaryForPro() async throws {
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    #expect(sut.workFilterLine(for: try zone(groups: ["group_one"])) == "Application filters: Group One")
  }

  @Test(arguments: [SubscriptionTier.free, .personal])
  func lineIsMarkedOffForNonPro(tier: SubscriptionTier) async throws {
    let sut = makeViewModel(tier: tier)
    await sut.loadCatalog()
    #expect(
      sut.workFilterLine(for: try zone(groups: ["group_one"]))
        == "Application filters: Group One (off)")
  }

  @Test func lineShowsRawCountWithoutCatalog() async throws {
    catalogStub.loadResult = .failure(DomainError.networkUnavailable)
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    #expect(
      sut.workFilterLine(for: try zone(tags: ["tag_a"], groups: ["group_one"]))
        == "Application filters: 2 picked")
  }

  @Test func lineShowsRawCountBeforeCatalogLoads() throws {
    let sut = makeViewModel(tier: .pro)
    #expect(
      sut.workFilterLine(for: try zone(tags: ["tag_a"], groups: ["group_one"]))
        == "Application filters: 2 picked")
  }

  @Test func loadCatalogFetchesOnce() async {
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    #expect(catalogStub.loadCalls == [false])
  }
}
