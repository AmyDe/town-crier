/// A type of work an application can be tagged with, as published by the server.
public struct WorkTag: Equatable, Hashable, Sendable {
  public let key: String
  public let label: String

  public init(key: String, label: String) {
    self.key = key
    self.label = label
  }
}

/// A named set of work tags, as published by the server.
public struct WorkTagGroup: Equatable, Hashable, Sendable {
  public let key: String
  public let label: String
  public let tags: [String]

  public init(key: String, label: String, tags: [String]) {
    self.key = key
    self.label = label
    self.tags = tags
  }
}

/// The server's vocabulary of work tags and groups. `tags` are in vocabulary
/// order and `groups` in display order.
public struct WorkTagCatalog: Equatable, Sendable {
  public let version: Int
  public let tags: [WorkTag]
  public let groups: [WorkTagGroup]

  public init(version: Int, tags: [WorkTag], groups: [WorkTagGroup]) {
    self.version = version
    self.tags = tags
    self.groups = groups
  }

  /// The keys that exist in the catalog, in the order given.
  public func knownTags(_ keys: [String]) -> [String] {
    let known = Set(tags.map(\.key))
    return keys.filter { known.contains($0) }
  }

  /// The keys that exist in the catalog, in the order given.
  public func knownGroups(_ keys: [String]) -> [String] {
    let known = Set(groups.map(\.key))
    return keys.filter { known.contains($0) }
  }

  /// The selected groups that contain `tag`, in display order.
  public func groupsCovering(
    tag: String,
    selectedGroups: some Collection<String>
  ) -> [WorkTagGroup] {
    let selected = Set(selectedGroups)
    return groups.filter { selected.contains($0.key) && $0.tags.contains(tag) }
  }

  /// "All applications" when nothing known is selected. Otherwise the labels of the selected
  /// groups (display order) then the selected tags no selected group covers
  /// (catalog order). More than two labels show the first two and " +N".
  public func summary(tags selectedTags: [String], groups selectedGroups: [String]) -> String {
    let chosenGroups = Set(selectedGroups)
    let chosenTags = Set(selectedTags)
    let activeGroups = groups.filter { chosenGroups.contains($0.key) }
    let covered = Set(activeGroups.flatMap(\.tags))
    let looseTags = tags.filter { chosenTags.contains($0.key) && !covered.contains($0.key) }
    let labels = activeGroups.map(\.label) + looseTags.map(\.label)
    switch labels.count {
    case 0:
      return "All applications"
    case 1, 2:
      return labels.joined(separator: ", ")
    default:
      return "\(labels[0]), \(labels[1]) +\(labels.count - 2)"
    }
  }

  /// The summary when no catalog is loaded: a raw count, or "All applications" when empty.
  public static func uncatalogedSummary(tags: [String], groups: [String]) -> String {
    let count = tags.count + groups.count
    return count == 0 ? "All applications" : "\(count) picked"
  }
}
