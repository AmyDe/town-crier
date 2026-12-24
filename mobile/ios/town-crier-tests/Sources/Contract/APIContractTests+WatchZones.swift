import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierData

extension IOSContract {
  private static let zoneId = "00000000-0000-4000-8000-0000000000a1"

  private static let preferenceKeys: Set<String> = [
    "zoneId", "newApplicationPush", "newApplicationEmail", "decisionPush", "decisionEmail",
  ]

  func verifyZonePreferences(_ harness: ContractHarness) async throws {
    let repository = APIZonePreferencesRepository(apiClient: harness.apiClient)
    let path = "/v1/me/watch-zones/\(Self.zoneId)/preferences"

    switch self {
    case .zonePreferencesGet:
      let preferences = try await repository.fetchPreferences(zoneId: Self.zoneId)
      try harness.expectSent("GET", path)
      expectKeys(try harness.response(), read: Self.preferenceKeys)
      #expect(
        preferences
          == ZoneNotificationPreferences(
            zoneId: Self.zoneId,
            newApplicationPush: false,
            newApplicationEmail: true,
            decisionPush: true,
            decisionEmail: false))
    case .zonePreferencesSave, .zonePreferencesSaveMixed:
      let mixed = self == .zonePreferencesSaveMixed
      try await repository.updatePreferences(
        ZoneNotificationPreferences(
          zoneId: Self.zoneId,
          newApplicationPush: true,
          newApplicationEmail: !mixed,
          decisionPush: !mixed,
          decisionEmail: true))
      try harness.expectSent("PUT", path)
      try harness.expectBodyMatchesGolden()
      // The save discards the response body.
      expectKeys(try harness.response(), read: [], ignored: Self.preferenceKeys)
    default:
      Issue.record("\(rawValue) is not a zone preferences contract")
    }
  }

  func verifyZoneList(_ harness: ContractHarness) async throws {
    let zones = try await APIWatchZoneRepository(apiClient: harness.apiClient).loadAll()

    try harness.expectSent("GET", "/v1/me/watch-zones")
    let response = try harness.response()
    expectKeys(response, read: ["zones"])
    for zone in response["zones"]?.elements ?? [] {
      expectKeys(
        zone,
        read: [
          "id", "name", "latitude", "longitude", "radiusMetres", "pushEnabled",
          "emailInstantEnabled", "paused", "workTags", "workTagGroups", "boundary",
        ])
      if let boundary = zone["boundary"], boundary != .null {
        expectKeys(boundary, read: ["type", "coordinates"])
      }
    }
    let expected = [
      try WatchZone(
        id: WatchZoneId(Self.zoneId),
        name: "Example Square",
        centre: Coordinate(latitude: 52.2053, longitude: 0.1218),
        radiusMetres: 1500,
        pushEnabled: true,
        emailInstantEnabled: false,
        paused: false,
        boundary: nil,
        workTags: ["loft_dormer"],
        workTagGroups: ["renewables"]
      ),
      try WatchZone(
        id: WatchZoneId("00000000-0000-4000-8000-0000000000a2"),
        name: "Example Field",
        centre: Coordinate(latitude: 52.206499999926585, longitude: 0.12199999999985288),
        radiusMetres: 389.3261433173386,
        pushEnabled: false,
        emailInstantEnabled: true,
        paused: true,
        boundary: contractBoundary(),
        workTags: ["solar_pv"],
        workTagGroups: ["builders"]
      ),
    ]
    #expect(zones == expected)
  }

  func verifyZoneCreate(_ harness: ContractHarness) async throws {
    let zone: WatchZone
    switch self {
    case .zoneCreate:
      zone = try circleZone()
    case .zoneCreateAlertsOff:
      zone = try circleZone(alerts: false)
    case .zoneCreateShape:
      zone = try shapeZone()
    case .zoneCreateWorkTags:
      zone = try shapeZone(tags: ["loft_dormer", "solar_pv"], groups: ["renewables"])
    default:
      Issue.record("\(rawValue) is not a zone create contract")
      return
    }

    try await APIWatchZoneRepository(apiClient: harness.apiClient).save(zone)

    try harness.expectSent("POST", "/v1/me/watch-zones")
    try harness.expectBodyMatchesGolden()
    if goldens.response {
      // The create discards the response body.
      expectKeys(
        try harness.response(),
        read: [],
        ignored: [
          "latitude", "longitude", "radiusMetres", "boundary", "workTags", "workTagGroups",
          "nearbyApplications",
        ])
    }
  }

  func verifyZoneUpdate(_ harness: ContractHarness) async throws {
    let zone: WatchZone
    var workFilter = WorkFilterUpdate.unchanged
    // The zones carry a work filter so that `.unchanged` is shown to omit it.
    let tags = ["loft_dormer", "solar_pv"]
    let groups = ["renewables"]
    switch self {
    case .zoneUpdate:
      zone = try circleZone(tags: tags, groups: groups)
    case .zoneUpdateAlertsOff:
      zone = try circleZone(alerts: false, tags: tags, groups: groups)
    case .zoneUpdateShape:
      zone = try shapeZone(tags: tags, groups: groups)
    case .zoneUpdateWorkTags:
      zone = try shapeZone(tags: tags, groups: groups)
      workFilter = .set(tags: tags, groups: groups)
    default:
      Issue.record("\(rawValue) is not a zone update contract")
      return
    }

    try await APIWatchZoneRepository(apiClient: harness.apiClient)
      .update(zone, workFilter: workFilter)

    try harness.expectSent("PATCH", "/v1/me/watch-zones/\(Self.zoneId)")
    try harness.expectBodyMatchesGolden()
    // The update discards the response body.
    expectKeys(try harness.response(), read: [], ignored: ["zone"])
    expectKeys(
      try harness.response()["zone"],
      read: [],
      ignored: [
        "id", "name", "latitude", "longitude", "radiusMetres", "pushEnabled",
        "emailInstantEnabled", "paused", "workTags", "workTagGroups", "boundary",
      ])
  }

  private func circleZone(
    alerts: Bool = true,
    tags: [String] = [],
    groups: [String] = []
  ) throws -> WatchZone {
    try WatchZone(
      id: WatchZoneId(Self.zoneId),
      name: "Example Square",
      centre: Coordinate(latitude: 52.2053, longitude: 0.1218),
      radiusMetres: 1500,
      pushEnabled: alerts,
      emailInstantEnabled: alerts,
      workTags: tags,
      workTagGroups: groups
    )
  }

  private func shapeZone(tags: [String] = [], groups: [String] = []) throws -> WatchZone {
    try WatchZone(
      id: WatchZoneId(Self.zoneId),
      name: "Example Field",
      centre: Coordinate(latitude: 52.2065, longitude: 0.122),
      radiusMetres: 400,
      boundary: contractBoundary(),
      workTags: tags,
      workTagGroups: groups
    )
  }
}
