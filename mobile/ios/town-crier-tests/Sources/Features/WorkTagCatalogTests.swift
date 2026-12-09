import Testing
import TownCrierDomain

@Suite("WorkTagCatalog")
struct WorkTagCatalogTests {
  private let catalog = WorkTagCatalog.fixture

  @Test("summary of an empty selection is All")
  func summaryEmpty() {
    #expect(catalog.summary(tags: [], groups: []) == "All applications")
  }

  @Test("summary of one tag is its label")
  func summaryOneTag() {
    #expect(catalog.summary(tags: ["tag_d"], groups: []) == "Delta works")
  }

  @Test("summary of two labels joins with a comma")
  func summaryTwo() {
    #expect(
      catalog.summary(tags: [], groups: ["group_one", "group_two"]) == "Group One, Group Two")
  }

  @Test("summary of three labels shows two and +1")
  func summaryThree() {
    #expect(
      catalog.summary(tags: ["tag_d"], groups: ["group_one", "group_two"])
        == "Group One, Group Two +1")
  }

  @Test("summary drops unknown keys")
  func summaryUnknownDropped() {
    #expect(catalog.summary(tags: ["nope"], groups: ["missing"]) == "All applications")
    #expect(catalog.summary(tags: ["nope", "tag_a"], groups: ["missing"]) == "Alpha works")
  }

  @Test("summary does not repeat tags covered by a selected group")
  func summaryCoveredTagsNotRepeated() {
    #expect(
      catalog.summary(tags: ["tag_a", "tag_d"], groups: ["group_one"]) == "Group One, Delta works")
  }

  @Test("summary lists groups in catalog order before tags in catalog order")
  func summaryOrdering() {
    #expect(
      catalog.summary(tags: ["tag_d", "tag_c"], groups: ["group_two", "group_one"])
        == "Group One, Group Two +1")
    #expect(catalog.summary(tags: ["tag_d", "tag_c"], groups: []) == "Charlie works, Delta works")
  }

  @Test("uncatalogedSummary shows a count or All")
  func uncatalogedSummary() {
    #expect(WorkTagCatalog.uncatalogedSummary(tags: [], groups: []) == "All applications")
    #expect(WorkTagCatalog.uncatalogedSummary(tags: ["a"], groups: ["b", "c"]) == "3 picked")
  }

  @Test("knownTags and knownGroups drop unknown keys")
  func knownFilters() {
    #expect(catalog.knownTags(["tag_a", "x"]) == ["tag_a"])
    #expect(catalog.knownGroups(["x", "group_two"]) == ["group_two"])
  }

  @Test("groupsCovering returns selected groups containing the tag in display order")
  func groupsCovering() {
    let both = catalog.groupsCovering(tag: "tag_b", selectedGroups: ["group_two", "group_one"])
    #expect(both.map(\.key) == ["group_one", "group_two"])
    #expect(
      catalog.groupsCovering(tag: "tag_b", selectedGroups: ["group_two"]).map(\.key) == [
        "group_two"
      ])
    #expect(catalog.groupsCovering(tag: "tag_d", selectedGroups: ["group_one"]).isEmpty)
  }
}
