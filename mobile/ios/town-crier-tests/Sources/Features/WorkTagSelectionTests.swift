import Testing
import TownCrierDomain

@testable import TownCrierPresentation

@Suite("WorkTagSelection")
struct WorkTagSelectionTests {
  private let catalog = WorkTagCatalog.fixture

  @Test func togglingGroupSelectsThenDeselects() {
    var sut = WorkTagSelection()
    sut.toggleGroup("group_one")
    #expect(sut.groups == ["group_one"])
    sut.toggleGroup("group_one")
    #expect(sut.groups.isEmpty)
  }

  @Test func selectedGroupLocksItsTags() {
    var sut = WorkTagSelection()
    sut.toggleGroup("group_one")
    #expect(sut.isLocked(tag: "tag_a", in: catalog))
    #expect(sut.isLocked(tag: "tag_b", in: catalog))
    #expect(!sut.isLocked(tag: "tag_c", in: catalog))
  }

  @Test func togglingLockedTagIsNoOp() {
    var sut = WorkTagSelection()
    sut.toggleGroup("group_one")
    sut.toggleTag("tag_a", in: catalog)
    #expect(sut.tags.isEmpty)
  }

  @Test func togglingUnlockedTagSelectsIt() {
    var sut = WorkTagSelection()
    sut.toggleTag("tag_d", in: catalog)
    #expect(sut.tags == ["tag_d"])
    sut.toggleTag("tag_d", in: catalog)
    #expect(sut.tags.isEmpty)
  }

  @Test func individuallyTickedTagSurvivesGroupUntick() {
    var sut = WorkTagSelection(tags: ["tag_a"])
    sut.toggleGroup("group_one")
    sut.toggleGroup("group_one")
    #expect(sut.tags == ["tag_a"])
    #expect(!sut.isLocked(tag: "tag_a", in: catalog))
  }

  @Test func lockingGroupLabelsAreInDisplayOrder() {
    var sut = WorkTagSelection()
    sut.toggleGroup("group_two")
    sut.toggleGroup("group_one")
    #expect(sut.lockingGroupLabels(tag: "tag_b", in: catalog) == ["Group One", "Group Two"])
    #expect(sut.lockingGroupLabels(tag: "tag_d", in: catalog).isEmpty)
  }

  @Test func uncoveredTagsAreCounted() {
    let sut = WorkTagSelection(tags: ["tag_a", "tag_d"], groups: ["group_one"])
    #expect(sut.hasUncoveredTags(in: catalog))
    #expect(sut.uncoveredTagCount(in: catalog) == 1)
  }

  @Test func initialModeIsSimpleWithoutUncoveredTags() {
    #expect(WorkTagSelection().initialMode(in: catalog) == .simple)
    #expect(WorkTagSelection(tags: ["tag_a"], groups: ["group_one"]).initialMode(in: catalog) == .simple)
    #expect(WorkTagSelection(groups: ["group_two"]).initialMode(in: catalog) == .simple)
  }

  @Test func initialModeIsAdvancedWithUncoveredTags() {
    #expect(WorkTagSelection(tags: ["tag_d"]).initialMode(in: catalog) == .advanced)
    #expect(WorkTagSelection(tags: ["tag_d"], groups: ["group_one"]).initialMode(in: catalog) == .advanced)
  }

  @Test func unknownKeysAreIgnoredForMode() {
    #expect(WorkTagSelection(tags: ["gone"], groups: ["gone"]).initialMode(in: catalog) == .simple)
  }

  @Test func clearEmptiesBoth() {
    var sut = WorkTagSelection(tags: ["tag_a"], groups: ["group_one"])
    sut.clear()
    #expect(sut.isEmpty)
  }

  @Test func differsIsSetBased() {
    let original = WatchZone.cambridge
    _ = original
    let sut = WorkTagSelection(tags: ["tag_a", "tag_b"], groups: ["group_one"])
    #expect(!sut.differs(fromTags: ["tag_b", "tag_a", "tag_a"], groups: ["group_one"]))
    #expect(sut.differs(fromTags: ["tag_a"], groups: ["group_one"]))
    #expect(sut.differs(fromTags: ["tag_a", "tag_b"], groups: []))
  }

  @Test func initFromZoneCopiesKeys() {
    let zone = WatchZone.cambridge
    let sut = WorkTagSelection(zone: zone)
    #expect(sut.tags == Set(zone.workTags))
    #expect(sut.groups == Set(zone.workTagGroups))
  }
}
