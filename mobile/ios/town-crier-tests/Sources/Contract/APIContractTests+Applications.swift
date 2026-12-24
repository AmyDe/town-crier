import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierData

extension IOSContract {
  private static let applicationReadKeys: Set<String> = [
    "name", "areaName", "areaId", "address", "description", "appState", "startDate",
    "decidedDate", "longitude", "latitude", "url", "latestUnreadEvent",
  ]

  // Not carried into the domain model: the id is built from `areaId` and `name`.
  private static let applicationIgnoredKeys: Set<String> = [
    "uid", "postcode", "appType", "appSize", "consultedDate", "link", "lastDifferent",
  ]

  func verifyZoneApplicationList(_ harness: ContractHarness) async throws {
    let zoneId = "00000000-0000-4000-8000-0000000000a1"
    let zone = try WatchZone(
      id: WatchZoneId(zoneId),
      name: "Example Square",
      centre: Coordinate(latitude: 52.2053, longitude: 0.1218),
      radiusMetres: 1500
    )

    let applications = try await APIPlanningApplicationRepository(apiClient: harness.apiClient)
      .fetchApplications(for: zone)

    try harness.expectSent("GET", "/v1/me/watch-zones/\(zoneId)/applications")
    let response = try harness.response()
    for application in response.elements {
      expectApplicationKeys(application)
    }
    expectKeys(
      response.elements.first?["latestUnreadEvent"], read: ["type", "decision", "createdAt"])

    try #require(applications.count == 2)
    let event = LatestUnreadEvent(
      type: "DecisionUpdate",
      decision: "Permitted",
      createdAt: try contractTimestamp("2026-03-13T09:30:00Z")
    )
    #expect(try applications[0] == decidedApplication(latestUnreadEvent: event))
    try expectSparseApplication(applications[1])
  }

  func verifySavedApplicationList(_ harness: ContractHarness) async throws {
    let saved = try await APISavedApplicationRepository(apiClient: harness.apiClient).loadAll()

    try harness.expectSent("GET", "/v1/me/saved-applications")
    for row in try harness.response().elements {
      expectKeys(row, read: ["applicationUid", "savedAt", "application"])
      expectApplicationKeys(row["application"])
    }

    try #require(saved.count == 2)
    let savedAt = try contractTimestamp("2026-04-01T10:15:30Z")
    #expect(saved.map(\.applicationUid) == ["9001/24/00123/FUL", "9001/24/00456/LBC"])
    #expect(saved.map(\.savedAt) == [savedAt, savedAt])
    #expect(try saved[0].application == decidedApplication(latestUnreadEvent: nil))
    try expectSparseApplication(try #require(saved[1].application))
  }

  func verifySavedApplicationSaveLegacy(_ harness: ContractHarness) async throws {
    try await APISavedApplicationRepository(apiClient: harness.apiClient)
      .save(application: decidedApplication(latestUnreadEvent: nil))

    try harness.expectSent("PUT", "/v1/me/saved-applications/9001/24/00123/FUL")
    let body = try harness.sentBody()
    // `lastDifferent` is the time of sending, so only its format is checked.
    let format = /\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}(Z|[+-]\d{2}:\d{2})/
    guard case .string(let lastDifferent) = body["lastDifferent"] else {
      Issue.record("lastDifferent is missing or not a string")
      return
    }
    #expect(try format.wholeMatch(in: lastDifferent) != nil, "was \(lastDifferent)")
    #expect(
      try body.removing("lastDifferent") == harness.requestGolden().removing("lastDifferent"))
    #expect(try harness.requestGolden()["lastDifferent"] != nil)
  }

  private func expectApplicationKeys(_ application: ContractJSON?) {
    expectKeys(
      application, read: Self.applicationReadKeys, ignored: Self.applicationIgnoredKeys)
  }

  private func decidedApplication(
    latestUnreadEvent: LatestUnreadEvent?
  ) throws -> PlanningApplication {
    let received = try contractDay("2026-01-15")
    return PlanningApplication(
      id: PlanningApplicationId(authority: "9001", name: "24/00123/FUL"),
      reference: ApplicationReference("24/00123/FUL"),
      authority: LocalAuthority(code: "9001", name: "Exampleton"),
      status: .permitted,
      receivedDate: received,
      description: "Loft conversion with rear dormer and solar panels",
      address: "1 Example Street, Exampleton",
      location: try Coordinate(latitude: 52.206, longitude: 0.122),
      portalUrl: URL(string: "https://planning.example.org/24-00123-FUL"),
      statusHistory: [
        StatusEvent(status: .undecided, date: received),
        StatusEvent(status: .permitted, date: try contractDay("2026-03-12")),
      ],
      latestUnreadEvent: latestUnreadEvent
    )
  }

  /// The golden's second row has every nullable field null.
  private func expectSparseApplication(_ application: PlanningApplication) throws {
    // With no `startDate`, the received date falls back to the time of decoding.
    #expect(abs(application.receivedDate.timeIntervalSinceNow) < 60)
    #expect(
      application
        == PlanningApplication(
          id: PlanningApplicationId(authority: "9001", name: "24/00456/LBC"),
          reference: ApplicationReference("24/00456/LBC"),
          authority: LocalAuthority(code: "9001", name: "Exampleton"),
          status: .unknown,
          receivedDate: application.receivedDate,
          description: "Replacement windows",
          address: "2 Example Street, Exampleton"
        ))
  }
}
