import TownCrierDomain

extension WatchZoneEditorViewModel {
  public var isWorkFilterLocked: Bool {
    tier != .pro
  }

  public var hasStoredWorkFilter: Bool {
    !originalWorkTags.isEmpty || !originalWorkTagGroups.isEmpty
  }

  public var workFilterRowValue: String {
    if isWorkFilterLocked {
      guard hasStoredWorkFilter else { return "Pro" }
      return summary(tags: originalWorkTags, groups: originalWorkTagGroups)
    }
    switch catalogState {
    case .loading: return "Loading"
    case .failed: return "Unavailable"
    case .loaded(let catalog):
      return catalog.summary(
        tags: Array(workSelection.tags), groups: Array(workSelection.groups))
    }
  }

  public var workFilterFooter: String? {
    guard isWorkFilterLocked else { return nil }
    if hasStoredWorkFilter {
      return "Your trade filters are saved but switched off. Upgrade to Pro to use them again."
    }
    return
      "Find leads without the flood. Pick your trade, such as extensions or solar panels, "
      + "and only get alerts for applications that could be a lead. "
      + "Pick nothing and you get everything. Part of Pro."
  }

  /// The loaded catalog, or `nil` while loading or after a failure.
  public var catalog: WorkTagCatalog? {
    if case .loaded(let catalog) = catalogState { return catalog }
    return nil
  }

  /// Locked tiers go to plans. Otherwise opens the picker, first retrying a
  /// failed catalog load and opening only if the retry succeeds.
  public func tapWorkTypesRow() async {
    if isWorkFilterLocked {
      viewPlans()
    } else if catalog != nil {
      isWorkTagPickerPresented = true
    } else if catalogState == .failed {
      isWorkTagPickerPresented = await retryCatalog()
    }
  }

  public func loadCatalog() async {
    await fetchCatalog(bypassCache: false)
  }

  /// Refetches after a failure. Returns `true` when the catalog is now loaded,
  /// so the caller can open the picker.
  public func retryCatalog() async -> Bool {
    catalogState = .loading
    await fetchCatalog(bypassCache: false)
    return catalog != nil
  }

  func fetchCatalog(bypassCache: Bool) async {
    do {
      catalogState = .loaded(try await catalogRepository.load(bypassCache: bypassCache))
    } catch {
      if error.isCancellation { return }
      catalogState = .failed
    }
  }

  func summary(tags: [String], groups: [String]) -> String {
    if let catalog {
      return catalog.summary(tags: tags, groups: groups)
    }
    return WorkTagCatalog.uncatalogedSummary(tags: tags, groups: groups)
  }

  var selectedWorkTags: [String] {
    let keys = workSelection.tags.sorted()
    return catalog?.knownTags(keys) ?? keys
  }

  var selectedWorkTagGroups: [String] {
    let keys = workSelection.groups.sorted()
    return catalog?.knownGroups(keys) ?? keys
  }

  /// Keys to send with this save. A catalog that has not loaded cannot filter
  /// the keys, so they go unfiltered and the server rejects any stale one.
  func workFilterUpdate() -> (tags: [String], groups: [String], update: WorkFilterUpdate) {
    if isEditing {
      guard
        !isWorkFilterLocked,
        workSelection.differs(fromTags: originalWorkTags, groups: originalWorkTagGroups)
      else {
        return (originalWorkTags, originalWorkTagGroups, .unchanged)
      }
      let tags = selectedWorkTags
      let groups = selectedWorkTagGroups
      return (tags, groups, .set(tags: tags, groups: groups))
    }
    guard !isWorkFilterLocked, !workSelection.isEmpty else { return ([], [], .unchanged) }
    let tags = selectedWorkTags
    let groups = selectedWorkTagGroups
    return (tags, groups, .set(tags: tags, groups: groups))
  }
}
