import Foundation
import Testing

@testable import TownCrierDomain
@testable import TownCrierPresentation

@MainActor
@Suite("WatchZoneEditorViewModel — trade filters")
struct WatchZoneEditorViewModelWorkTagTests {
  private let spyGeocoder = SpyPostcodeGeocoder()
  private let spyRepository = SpyWatchZoneRepository()
  private let catalogStub = StubWorkTagCatalogRepository()

  private func makeViewModel(
    tier: SubscriptionTier,
    editing zone: WatchZone? = nil
  ) -> WatchZoneEditorViewModel {
    WatchZoneEditorViewModel(
      geocoder: spyGeocoder,
      repository: spyRepository,
      tier: tier,
      catalogRepository: catalogStub,
      editing: zone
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

  private func geocode(_ sut: WatchZoneEditorViewModel) async {
    sut.postcodeInput = "CB1 2AD"
    await sut.submitPostcode()
  }

  @Test func proRowShowsSummaryOnceLoaded() async throws {
    let sut = makeViewModel(tier: .pro, editing: try zone(groups: ["group_one"]))
    #expect(sut.workFilterRowValue == "Loading")
    await sut.loadCatalog()
    #expect(sut.workFilterRowValue == "Group One")
    #expect(sut.workFilterFooter == nil)
    #expect(!sut.isWorkFilterLocked)
  }

  @Test func proRowShowsAllWhenNothingPicked() async {
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    #expect(sut.workFilterRowValue == "All applications")
  }

  @Test(arguments: [SubscriptionTier.free, .personal])
  func nonProWithoutStoredFilterShowsProAndFooter(tier: SubscriptionTier) async {
    let sut = makeViewModel(tier: tier)
    await sut.loadCatalog()
    #expect(sut.isWorkFilterLocked)
    #expect(!sut.hasStoredWorkFilter)
    #expect(sut.workFilterRowValue == "Pro")
    #expect(
      sut.workFilterFooter
        == "Find leads without the flood. Pick your trade, such as extensions or solar panels, "
          + "and only get alerts for applications that could be a lead. "
          + "Pick nothing and you get everything. Part of Pro.")
  }

  @Test(arguments: [SubscriptionTier.free, .personal])
  func nonProWithStoredFilterShowsSummaryAndFooter(tier: SubscriptionTier) async throws {
    let sut = makeViewModel(tier: tier, editing: try zone(tags: ["tag_d"]))
    await sut.loadCatalog()
    #expect(sut.hasStoredWorkFilter)
    #expect(sut.workFilterRowValue == "Delta works")
    #expect(
      sut.workFilterFooter
        == "Your trade filters are saved but switched off. Upgrade to Pro to use them again.")
  }

  @Test func nonProStoredFilterBeforeCatalogShowsRawCount() throws {
    let sut = makeViewModel(tier: .free, editing: try zone(tags: ["tag_d"], groups: ["group_one"]))
    #expect(sut.workFilterRowValue == "2 picked")
  }

  @Test func nonProViewPlansFiresUpgrade() {
    let sut = makeViewModel(tier: .free)
    var fired = false
    sut.onUpgradeRequired = { fired = true }
    sut.viewPlans()
    #expect(fired)
  }

  @Test func catalogFailureShowsUnavailableAndRetryReloads() async {
    catalogStub.loadResult = .failure(DomainError.networkUnavailable)
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    #expect(sut.catalogState == .failed)
    #expect(sut.workFilterRowValue == "Unavailable")

    catalogStub.loadResult = .success(.fixture)
    let opened = await sut.retryCatalog()
    #expect(opened)
    #expect(sut.catalogState == .loaded(.fixture))
    #expect(catalogStub.loadCallCount == 2)
  }

  @Test func retryThatFailsAgainDoesNotOpenPicker() async {
    catalogStub.loadResult = .failure(DomainError.networkUnavailable)
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    let opened = await sut.retryCatalog()
    #expect(!opened)
    #expect(sut.catalogState == .failed)
  }

  @Test func missingCatalogRepositoryReportsTradeFiltersUnavailable() async {
    await #expect(throws: DomainError.unexpected("Trade filters are unavailable")) {
      try await UnavailableWorkTagCatalogRepository().load(bypassCache: false)
    }
  }

  @Test func createAsProWithSelectionSendsFilteredKeys() async {
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    await geocode(sut)
    sut.workSelection = WorkTagSelection(tags: ["tag_d", "gone"], groups: ["group_one", "gone"])

    await sut.save()

    let saved = spyRepository.saveCalls.first
    #expect(saved?.workTags == ["tag_d"])
    #expect(saved?.workTagGroups == ["group_one"])
  }

  @Test func createAsProWithoutSelectionSendsNothing() async {
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    await geocode(sut)
    await sut.save()
    #expect(spyRepository.saveCalls.first?.workTags.isEmpty == true)
    #expect(spyRepository.saveCalls.first?.workTagGroups.isEmpty == true)
  }

  @Test(arguments: [SubscriptionTier.free, .personal])
  func createAsNonProNeverSendsWorkKeys(tier: SubscriptionTier) async {
    let sut = makeViewModel(tier: tier)
    await sut.loadCatalog()
    await geocode(sut)
    sut.workSelection = WorkTagSelection(tags: ["tag_d"], groups: ["group_one"])
    await sut.save()
    #expect(spyRepository.saveCalls.first?.workTags.isEmpty == true)
    #expect(spyRepository.saveCalls.first?.workTagGroups.isEmpty == true)
  }

  @Test func createWithUnloadedCatalogSendsKeysUnfiltered() async {
    catalogStub.loadResult = .failure(DomainError.networkUnavailable)
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    await geocode(sut)
    sut.workSelection = WorkTagSelection(tags: ["tag_d"])
    await sut.save()
    #expect(spyRepository.saveCalls.first?.workTags == ["tag_d"])
  }

  @Test func editWithoutChangeSendsUnchanged() async throws {
    let sut = makeViewModel(tier: .pro, editing: try zone(tags: ["tag_d"], groups: ["group_one"]))
    await sut.loadCatalog()
    await sut.save()
    #expect(spyRepository.lastWorkFilter == .unchanged)
  }

  @Test func downgradedRenameSendsUnchangedEvenWithStaleKeys() async throws {
    let sut = makeViewModel(tier: .free, editing: try zone(tags: ["stale"], groups: ["old"]))
    await sut.loadCatalog()
    sut.nameInput = "Renamed"
    await sut.save()
    #expect(spyRepository.lastWorkFilter == .unchanged)
  }

  @Test func editWithChangeSendsSetFilteredThroughCatalog() async throws {
    let sut = makeViewModel(tier: .pro, editing: try zone(tags: ["tag_d"]))
    await sut.loadCatalog()
    sut.workSelection = WorkTagSelection(tags: ["tag_c", "gone"], groups: ["group_two", "gone"])
    await sut.save()
    #expect(spyRepository.lastWorkFilter == .set(tags: ["tag_c"], groups: ["group_two"]))
  }

  @Test func editClearingEverythingSendsEmptyLists() async throws {
    let sut = makeViewModel(tier: .pro, editing: try zone(tags: ["tag_d"], groups: ["group_one"]))
    await sut.loadCatalog()
    sut.workSelection.clear()
    await sut.save()
    #expect(spyRepository.lastWorkFilter == .set(tags: [], groups: []))
  }

  @Test func reorderedSelectionIsNotAChange() async throws {
    let sut = makeViewModel(tier: .pro, editing: try zone(tags: ["tag_a", "tag_d"]))
    await sut.loadCatalog()
    sut.workSelection = WorkTagSelection(tags: ["tag_d", "tag_a"])
    await sut.save()
    #expect(spyRepository.lastWorkFilter == .unchanged)
  }

  @Test func outOfDateKeysShowInlineErrorAndRefetchBypassingCache() async throws {
    let sut = makeViewModel(tier: .pro, editing: try zone())
    await sut.loadCatalog()
    sut.workSelection = WorkTagSelection(groups: ["group_one"])
    spyRepository.updateResult = .failure(DomainError.workTagsOutOfDate)

    let saved = await sut.save()

    #expect(!saved)
    #expect(sut.error == .workTagsOutOfDate)
    #expect(
      sut.error?.userMessage
        == "Those trade filters are out of date. Open Trade filters and pick again.")
    #expect(catalogStub.loadCalls == [false, true])
  }

  @Test func requiresProErrorRoutesToPlans() async throws {
    let sut = makeViewModel(tier: .pro, editing: try zone())
    await sut.loadCatalog()
    sut.workSelection = WorkTagSelection(groups: ["group_one"])
    spyRepository.updateResult = .failure(DomainError.insufficientEntitlement(required: "pro"))
    var fired = false
    sut.onUpgradeRequired = { fired = true }
    await sut.save()
    #expect(fired)
    #expect(sut.error == nil)
  }

  @Test func proTapWithLoadedCatalogOpensPicker() async {
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    await sut.tapWorkTypesRow()
    #expect(sut.isWorkTagPickerPresented)
  }

  @Test func proTapWithFailedCatalogRetriesAndOpensOnSuccess() async {
    catalogStub.loadResult = .failure(DomainError.networkUnavailable)
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    catalogStub.loadResult = .success(.fixture)
    await sut.tapWorkTypesRow()
    #expect(sut.isWorkTagPickerPresented)
    #expect(catalogStub.loadCallCount == 2)
  }

  @Test func proTapWithFailedCatalogStaysClosedWhenRetryFails() async {
    catalogStub.loadResult = .failure(DomainError.networkUnavailable)
    let sut = makeViewModel(tier: .pro)
    await sut.loadCatalog()
    await sut.tapWorkTypesRow()
    #expect(!sut.isWorkTagPickerPresented)
    #expect(sut.catalogState == .failed)
  }

  @Test func lockedTapOpensPlansAndNeverThePicker() async {
    let sut = makeViewModel(tier: .free)
    await sut.loadCatalog()
    var fired = false
    sut.onUpgradeRequired = { fired = true }
    await sut.tapWorkTypesRow()
    #expect(fired)
    #expect(!sut.isWorkTagPickerPresented)
  }
}

@Suite("WorkTagPickerCopy")
struct WorkTagPickerCopyTests {
  private let otherDetail = "Anything that does not fit our other types."

  @Test func featureIsNamedTradeFilters() {
    #expect(WorkTagPickerCopy.title == "Trade filters")
    #expect(WorkTagPickerCopy.openHint == "Opens the trade filters picker")
  }

  @Test func introExplainsPicking() {
    #expect(
      WorkTagPickerCopy.intro
        == "Pick your trade and you'll only get alerts for applications that could be a lead. "
          + "Tick as many as you like, in Simple and Advanced. "
          + "Pick nothing and you get every application in this zone.")
  }

  @Test func modeCaptionExplainsSimpleAndAdvanced() {
    #expect(
      WorkTagPickerCopy.modeCaption
        == "Simple picks whole trades. Advanced picks single types. You can mix both.")
  }

  @Test(arguments: [1, 3])
  func extraAdvancedTagsAreCounted(count: Int) {
    #expect(
      WorkTagPickerCopy.extraAdvancedPicks(count) == "Plus \(count) more picked in Advanced.")
  }

  @Test func footerStatesScopeAndAccuracy() {
    #expect(
      WorkTagPickerCopy.footer
        == "This applies to push alerts, emails and webhooks. "
          + "We sort applications automatically, "
          + "so the odd one gets missed or lands in the wrong group.")
  }

  @Test func otherGroupShowsExplanation() {
    let group = WorkTagGroup(key: "other", label: "Other work", tags: ["tag_x"])
    let tags = [WorkTag(key: "tag_x", label: "Misc")]
    #expect(WorkTagPickerCopy.groupDetail(for: group, tags: tags) == otherDetail)
  }

  @Test func ordinaryGroupJoinsMemberLabels() {
    let group = WorkTagGroup(key: "group_one", label: "Group One", tags: ["a", "b"])
    let tags = [WorkTag(key: "a", label: "Alpha"), WorkTag(key: "b", label: "Beta")]
    #expect(WorkTagPickerCopy.groupDetail(for: group, tags: tags) == "Alpha, Beta")
  }

  @Test func otherTagShowsExplanationWhenUnlocked() {
    #expect(WorkTagPickerCopy.tagDetail(key: "other", lockedBy: nil) == otherDetail)
  }

  @Test func otherTagShowsLockWhenLocked() {
    #expect(WorkTagPickerCopy.tagDetail(key: "other", lockedBy: ["Other work"]) == "From Other work")
  }

  @Test func ordinaryTagHasNoDetailWhenUnlocked() {
    #expect(WorkTagPickerCopy.tagDetail(key: "tag_a", lockedBy: nil) == nil)
  }
}
