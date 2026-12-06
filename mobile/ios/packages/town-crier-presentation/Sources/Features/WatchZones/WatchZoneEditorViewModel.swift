import Combine
import Foundation
import TownCrierDomain

/// Whether a watch zone is drawn as a circle (radius-based, the default) or a
/// custom polygon shape. Free tier is locked to `.circle`;
/// Personal/Pro may switch to `.custom` — see
/// ``WatchZoneEditorViewModel/canDrawCustomShape``.
public enum WatchZoneShapeMode: Hashable, Sendable {
  case circle
  case custom
}

/// Drives create/edit of a single watch zone with postcode geocoding and tier-based radius limits.
@MainActor
public final class WatchZoneEditorViewModel: ObservableObject, EntitlementGatingViewModel {
  @Published public var nameInput: String = ""
  @Published public var postcodeInput: String = ""
  @Published public var selectedRadiusMetres: Double = 1000
  @Published public var pushEnabled: Bool = true
  @Published public var emailInstantEnabled: Bool = true
  @Published public private(set) var geocodedCoordinate: Coordinate?
  @Published public private(set) var isLoading = false
  @Published public internal(set) var error: DomainError?

  @Published public private(set) var shapeMode: WatchZoneShapeMode = .circle

  /// The work filter being edited. The picker binds to this; ``save()`` persists it.
  @Published public var workSelection: WorkTagSelection
  @Published public private(set) var catalogState: WorkTagCatalogState = .loading

  /// An OPEN ring in drop order (the first vertex is not repeated at the end).
  /// ``save()`` closes and validates it.
  @Published public private(set) var boundaryVertices: [Coordinate] = []

  private static let minimumBoundaryVertexCount = 3

  /// Drives the in-editor subscription upsell sheet. Non-nil while the gate is
  /// presented for the given entitlement; cleared when the sheet dismisses.
  @Published public var entitlementGate: Entitlement?

  var onSave: ((WatchZone) -> Void)?

  /// Invoked when a save fails because the user has hit their tier's watch-zone
  /// quota. The coordinator dismisses the editor and presents the
  /// subscription paywall — no inline error is shown for this case.
  public var onUpgradeRequired: (() -> Void)?

  public let isEditing: Bool

  private let geocoder: PostcodeGeocoder
  private let repository: WatchZoneRepository
  private let limits: WatchZoneLimits
  private let tier: SubscriptionTier
  private let existingId: WatchZoneId?
  private let catalogRepository: WorkTagCatalogRepository
  private let originalWorkTags: [String]
  private let originalWorkTagGroups: [String]

  public init(
    geocoder: PostcodeGeocoder,
    repository: WatchZoneRepository,
    tier: SubscriptionTier,
    catalogRepository: WorkTagCatalogRepository = UnavailableWorkTagCatalogRepository(),
    editing zone: WatchZone? = nil
  ) {
    self.geocoder = geocoder
    self.repository = repository
    self.catalogRepository = catalogRepository
    self.originalWorkTags = zone?.workTags ?? []
    self.originalWorkTagGroups = zone?.workTagGroups ?? []
    self.workSelection = zone.map(WorkTagSelection.init(zone:)) ?? WorkTagSelection()
    self.limits = WatchZoneLimits(tier: tier)
    self.tier = tier
    self.isEditing = zone != nil
    self.existingId = zone?.id

    if let zone {
      self.nameInput = zone.name
      self.selectedRadiusMetres = zone.radiusMetres
      self.geocodedCoordinate = zone.centre
      self.pushEnabled = zone.pushEnabled
      self.emailInstantEnabled = zone.emailInstantEnabled
      if let boundary = zone.boundary {
        self.shapeMode = .custom
        self.boundaryVertices = Array(boundary.vertices.dropLast())
      }
    }
  }

  // MARK: - Types of work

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
      return "Your types of work are saved but switched off. Upgrade to Pro to use them again."
    }
    return "Only get alerts for the work you do, such as extensions or solar panels. Part of Pro."
  }

  /// The loaded catalog, or `nil` while loading or after a failure.
  public var catalog: WorkTagCatalog? {
    if case .loaded(let catalog) = catalogState { return catalog }
    return nil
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

  private func fetchCatalog(bypassCache: Bool) async {
    do {
      catalogState = .loaded(try await catalogRepository.load(bypassCache: bypassCache))
    } catch {
      if error.isCancellation { return }
      catalogState = .failed
    }
  }

  private func summary(tags: [String], groups: [String]) -> String {
    if let catalog {
      return catalog.summary(tags: tags, groups: groups)
    }
    return WorkTagCatalog.uncatalogedSummary(tags: tags, groups: groups)
  }

  private func sortedKeys(_ keys: Set<String>, known: (([String]) -> [String])?) -> [String] {
    let sorted = keys.sorted()
    return known?(sorted) ?? sorted
  }

  private var selectedWorkTags: [String] {
    sortedKeys(workSelection.tags, known: catalog.map { $0.knownTags })
  }

  private var selectedWorkTagGroups: [String] {
    sortedKeys(workSelection.groups, known: catalog.map { $0.knownGroups })
  }

  public var isPostcodeFieldVisible: Bool {
    !isEditing
  }

  public var maxRadiusMetres: Double {
    limits.maxRadiusMetres
  }

  /// Whether the user's tier still has radius headroom to unlock — true for any
  /// tier below the top (Pro, 10 km). Drives the "Unlock larger zones" chip
  /// shown beneath the radius slider, mirroring the onboarding wizard.
  public var canUnlockLargerRadius: Bool {
    tier < .pro
  }

  /// Proactive UI gate exposing the session's tier to entitlement-aware controls
  /// (e.g. ``GatedToggle``) without a network round-trip.
  public var featureGate: FeatureGate {
    FeatureGate(tier: tier)
  }

  /// The entitlement that the per-zone instant push/email toggles are gated behind.
  ///
  /// Instant alerts (push and instant email) are paid-only; free accounts receive
  /// the weekly digest only and the server never delivers instant alerts to them.
  /// All paid entitlements travel together in ``EntitlementMap``, so any
  /// paid-only entitlement correctly distinguishes free (locked) from paid (open).
  public var instantAlertEntitlement: Entitlement {
    .statusChangeAlerts
  }

  /// The notifications section is always shown. For free accounts the instant
  /// push/email toggles render locked with an upgrade prompt via ``GatedToggle``;
  /// for Personal/Pro they are fully interactive.
  public var areNotificationTogglesVisible: Bool {
    true
  }

  /// Surfaces the in-editor subscription upsell when a free-tier user taps a locked
  /// instant-alert toggle. Routes through the entitlement gate so the editor stays
  /// open and the user can dismiss without losing their work.
  public func requestInstantAlertUpgrade() {
    entitlementGate = instantAlertEntitlement
  }

  /// Invoked when the user taps "View Plans" in the upsell sheet — hands off to the
  /// coordinator (via ``onUpgradeRequired``) to present the subscription screen.
  public func viewPlans() {
    onUpgradeRequired?()
  }

  /// Whether to show the large-zone warning: the radius in circle mode, the
  /// drawn polygon in custom mode (false until the vertices form a valid
  /// boundary). See ``LargeZone``.
  public var showsLargeZoneWarning: Bool {
    switch shapeMode {
    case .circle:
      return LargeZone.isLarge(radiusMetres: selectedRadiusMetres)
    case .custom:
      guard let boundary = try? WatchZoneBoundary(vertices: boundaryVertices) else { return false }
      return LargeZone.isLarge(boundary: boundary)
    }
  }

  // MARK: - Shape mode (GH#1031)

  /// Whether the current tier may draw a custom-shape zone at all — gates
  /// showing the Circle/Custom segmented control in the View. Free tier is
  /// always `false`; Personal/Pro are `true`. Mirrors the server's
  /// `SubscriptionTier.AllowsCustomBoundary()` via `WatchZoneLimits`.
  public var canDrawCustomShape: Bool {
    limits.allowsCustomBoundary
  }

  /// Whether ``boundaryVertices`` currently has enough points to form a
  /// valid polygon (the domain layer's geometric minimum of 3). Drives the
  /// Save button's enabled state while ``shapeMode`` is `.custom`.
  public var canFinishCustomShape: Bool {
    boundaryVertices.count >= Self.minimumBoundaryVertexCount
  }

  /// True when editing an existing custom-shape zone on a tier that can no
  /// longer draw one (a Free-tier user who downgraded after saving a
  /// polygon zone — the paused-zone posture keeps the zone editable,
  /// never silently converted). ``shapeMode`` is `.custom` here because it
  /// reflects the zone's actual stored shape, not the tier's entitlement —
  /// see the `editing:` initializer — so the View must check this
  /// separately to keep the drawing UI out of a Free tier's reach.
  public var isCustomShapeLocked: Bool {
    shapeMode == .custom && !canDrawCustomShape
  }

  /// Switches between Circle and Custom. A request to switch to `.custom`
  /// on a tier that doesn't allow it (``canDrawCustomShape`` is `false`) is
  /// silently ignored — defense in depth behind the View only offering the
  /// control on paid tiers.
  public func selectShapeMode(_ mode: WatchZoneShapeMode) {
    guard mode != .custom || canDrawCustomShape else { return }
    shapeMode = mode
  }

  /// Appends a new vertex at the end of the ring being drawn.
  public func addVertex(_ coordinate: Coordinate) {
    boundaryVertices.append(coordinate)
  }

  /// Moves the vertex at `index` to `coordinate` (e.g. after a drag). A
  /// stale or out-of-range index is a no-op rather than a crash.
  public func moveVertex(at index: Int, to coordinate: Coordinate) {
    guard boundaryVertices.indices.contains(index) else { return }
    boundaryVertices[index] = coordinate
  }

  /// Removes the vertex at `index`. A stale or out-of-range index is a
  /// no-op rather than a crash.
  public func removeVertex(at index: Int) {
    guard boundaryVertices.indices.contains(index) else { return }
    boundaryVertices.remove(at: index)
  }

  /// Removes the most recently added vertex. A no-op on an empty ring.
  public func undoLastVertex() {
    guard !boundaryVertices.isEmpty else { return }
    boundaryVertices.removeLast()
  }

  /// Validates the current vertices as a closed ring without saving —
  /// invoked when the user taps the first vertex to close the shape while
  /// drawing (``BoundaryDrawingMapView``). Surfaces problems (self-
  /// intersection, an out-of-UK vertex, a duplicate point) immediately via
  /// ``error`` rather than waiting for Save; below the minimum vertex count
  /// this is a silent no-op since there's nothing yet to validate.
  public func finishDrawing() {
    guard canFinishCustomShape else { return }
    do {
      _ = try WatchZoneBoundary(vertices: boundaryVertices)
      error = nil
    } catch {
      handleError(error)
    }
  }

  public func submitPostcode() async {
    isLoading = true
    error = nil

    let postcode: Postcode
    do {
      postcode = try Postcode(postcodeInput)
    } catch {
      handleError(error)
      isLoading = false
      return
    }

    do {
      geocodedCoordinate = try await geocoder.geocode(postcode)
      if nameInput.trimmingCharacters(in: .whitespaces).isEmpty {
        nameInput = postcode.value
      }
    } catch {
      handleError(error)
    }

    isLoading = false
  }

  /// Persists the zone. Returns `true` only on success.
  ///
  /// On `DomainError.insufficientEntitlement` it calls `onUpgradeRequired` and
  /// leaves `error` unset. All other failures set `error`.
  @discardableResult
  public func save() async -> Bool {
    error = nil

    let boundary: WatchZoneBoundary?
    let centre: Coordinate
    let radius: Double

    switch shapeMode {
    case .circle:
      guard let coordinate = geocodedCoordinate else { return false }
      boundary = nil
      centre = coordinate
      radius = limits.clampRadius(selectedRadiusMetres)
    case .custom:
      guard canFinishCustomShape else { return false }
      do {
        let builtBoundary = try WatchZoneBoundary(vertices: boundaryVertices)
        let centroid = builtBoundary.centroid
        centre = try Coordinate(latitude: centroid.latitude, longitude: centroid.longitude)
        radius = builtBoundary.enclosingRadiusMetres
        boundary = builtBoundary
      } catch {
        handleError(error)
        return false
      }
    }

    let workFilter = workFilterUpdate()
    do {
      let zone = try WatchZone(
        id: existingId ?? WatchZoneId(),
        name: nameInput,
        centre: centre,
        radiusMetres: radius,
        pushEnabled: pushEnabled,
        emailInstantEnabled: emailInstantEnabled,
        boundary: boundary,
        workTags: workFilter.tags,
        workTagGroups: workFilter.groups
      )
      if isEditing {
        try await repository.update(zone, workFilter: workFilter.update)
      } else {
        try await repository.save(zone)
      }
      onSave?(zone)
      return true
    } catch DomainError.insufficientEntitlement {
      onUpgradeRequired?()
      return false
    } catch DomainError.workTagsOutOfDate {
      error = .workTagsOutOfDate
      await fetchCatalog(bypassCache: true)
      return false
    } catch {
      handleError(error)
      return false
    }
  }

  /// Keys to send with this save. A catalog that has not loaded cannot filter
  /// the keys, so they go unfiltered and the server rejects any stale one.
  private func workFilterUpdate() -> (tags: [String], groups: [String], update: WorkFilterUpdate) {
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

/// Load state of the work tag catalog in the editor.
public enum WorkTagCatalogState: Equatable, Sendable {
  case loading
  case loaded(WorkTagCatalog)
  case failed
}

/// Stands in when no catalog repository is injected: loading always fails.
public struct UnavailableWorkTagCatalogRepository: WorkTagCatalogRepository {
  public init() {}

  public func load(bypassCache: Bool) async throws -> WorkTagCatalog {
    throw DomainError.unexpected("Types of work are unavailable")
  }
}
