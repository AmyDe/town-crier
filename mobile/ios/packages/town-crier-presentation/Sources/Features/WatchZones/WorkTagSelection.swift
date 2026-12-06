import TownCrierDomain

/// Which list the work tag picker shows.
public enum WorkTagPickerMode: Hashable, Sendable {
  case simple
  case advanced
}

/// The in-memory work filter being edited: selected group keys and tag keys.
public struct WorkTagSelection: Equatable, Sendable {
  public private(set) var tags: Set<String>
  public private(set) var groups: Set<String>

  public init(tags: Set<String> = [], groups: Set<String> = []) {
    self.tags = tags
    self.groups = groups
  }

  public init(zone: WatchZone) {
    self.init(tags: Set(zone.workTags), groups: Set(zone.workTagGroups))
  }

  public var isEmpty: Bool {
    tags.isEmpty && groups.isEmpty
  }

  public mutating func toggleGroup(_ key: String) {
    if groups.contains(key) {
      groups.remove(key)
    } else {
      groups.insert(key)
    }
  }

  /// A tag covered by a selected group is locked and ignores the toggle.
  public mutating func toggleTag(_ key: String, in catalog: WorkTagCatalog) {
    guard !isLocked(tag: key, in: catalog) else { return }
    if tags.contains(key) {
      tags.remove(key)
    } else {
      tags.insert(key)
    }
  }

  public mutating func clear() {
    tags = []
    groups = []
  }

  public func isLocked(tag: String, in catalog: WorkTagCatalog) -> Bool {
    !catalog.groupsCovering(tag: tag, selectedGroups: groups).isEmpty
  }

  public func lockingGroupLabels(tag: String, in catalog: WorkTagCatalog) -> [String] {
    catalog.groupsCovering(tag: tag, selectedGroups: groups).map(\.label)
  }

  public func uncoveredTagCount(in catalog: WorkTagCatalog) -> Int {
    catalog.knownTags(Array(tags)).filter { !isLocked(tag: $0, in: catalog) }.count
  }

  public func hasUncoveredTags(in catalog: WorkTagCatalog) -> Bool {
    uncoveredTagCount(in: catalog) > 0
  }

  public func initialMode(in catalog: WorkTagCatalog) -> WorkTagPickerMode {
    hasUncoveredTags(in: catalog) ? .advanced : .simple
  }

  /// Compares as sets, ignoring order and duplicates.
  public func differs(fromTags originalTags: [String], groups originalGroups: [String]) -> Bool {
    tags != Set(originalTags) || groups != Set(originalGroups)
  }
}
