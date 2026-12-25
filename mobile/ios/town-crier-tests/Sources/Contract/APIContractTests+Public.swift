import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierData

extension IOSContract {
  private static let publicReadKeys: Set<String> = [
    "name", "areaName", "areaId", "address", "description", "appState", "startDate",
    "decidedDate", "longitude", "latitude", "url", "authoritySlug",
  ]

  private static let publicIgnoredKeys: Set<String> = [
    "uid", "postcode", "appType", "appSize", "consultedDate", "link", "lastDifferent",
  ]

  func verifyPublic(_ harness: ContractHarness) async throws {
    switch self {
    case .publicNearPoint:
      try await verifyNearPoint(harness)
    case .publicClusters:
      try await verifyPublicClusters(harness)
    default:
      try await verifyBySlug(harness)
    }
    harness.expectNoAuthorization()
  }

  private func verifyNearPoint(_ harness: ContractHarness) async throws {
    let applications = try await APIAnonymousApplicationsRepository(
      apiClient: harness.anonymousClient
    ).fetchNearby(
      latitude: 52.2053,
      longitude: 0.1218,
      radiusMetres: 1500,
      limit: 200,
      sort: .recent)

    try harness.expectSent(
      "GET",
      "/v1/applications/near-point",
      query: [
        "lat": "52.2053", "lng": "0.1218", "radius": "1500.0", "limit": "200", "sort": "recent",
      ])
    for row in try harness.response().elements {
      expectKeys(row, read: Self.publicReadKeys, ignored: Self.publicIgnoredKeys)
    }

    try #require(applications.count == 2)
    #expect(try applications[0] == publicApplication())
    // With no `startDate`, the received date falls back to the time of decoding.
    #expect(abs(applications[1].receivedDate.timeIntervalSinceNow) < 60)
    #expect(
      applications[1]
        == PlanningApplication(
          id: PlanningApplicationId(authority: "9001", name: "24/00456/LBC"),
          reference: ApplicationReference("24/00456/LBC"),
          authority: LocalAuthority(code: "9001", name: "Exampleton", slug: "exampleton"),
          status: .unknown,
          receivedDate: applications[1].receivedDate,
          description: "Replacement windows",
          address: "2 Example Street, Exampleton"
        ))
  }

  private func verifyBySlug(_ harness: ContractHarness) async throws {
    let application = try await APIAnonymousApplicationDetailRepository(
      apiClient: harness.anonymousClient
    ).fetchApplication(bySlug: "croydon", ref: "24/00123/FUL", linkCode: nil)

    try harness.expectSent("GET", "/v1/applications/by-slug/croydon/24/00123/FUL")
    expectKeys(
      try harness.response(),
      read: Self.publicReadKeys.union(["latestUnreadEvent"]),
      ignored: Self.publicIgnoredKeys)

    #expect(try application == publicApplication())
  }

  private func verifyPublicClusters(_ harness: ContractHarness) async throws {
    let clusters = try await APIAnonymousApplicationsRepository(
      apiClient: harness.anonymousClient
    ).fetchClusters(
      latitude: 52.2053,
      longitude: 0.1218,
      radiusMetres: 1500,
      viewport: MapViewport(west: 0.1, south: 52.19, east: 0.14, north: 52.22),
      zoom: 14)

    try harness.expectSent(
      "GET",
      "/v1/applications/clusters",
      query: [
        "lat": "52.2053", "lng": "0.1218", "radius": "1500.0", "bbox": "0.1,52.19,0.14,52.22",
        "zoom": "14",
      ])
    expectClusterKeys(try harness.response())

    #expect(try clusters == expectedClusters())
  }

  private func expectedClusters() throws -> [AnonymousMapCluster] {
    let pin = member("301", "24/00123/FUL", slug: "croydon")
    let neighbour = member("301", "24/00789/HSE", slug: "croydon")
    let unresolved = member("9001", "24/00456/LBC", slug: "")
    return [
      try cluster(52.206, 0.122, [.permitted: 1], member: pin),
      try cluster(52.207, 0.124, [.undecided: 3, .rejected: 2]),
      try cluster(52.208, 0.125, [.undecided: 2], members: [neighbour, pin]),
      try cluster(52.204, 0.119, [.conditions: 1], member: unresolved),
    ]
  }

  private func member(_ authority: String, _ name: String, slug: String) -> AnonymousClusterMember {
    AnonymousClusterMember(authority: authority, name: name, authoritySlug: slug)
  }

  private func cluster(
    _ latitude: Double,
    _ longitude: Double,
    _ statusCounts: [ApplicationStatus: Int],
    member: AnonymousClusterMember? = nil,
    members: [AnonymousClusterMember] = []
  ) throws -> AnonymousMapCluster {
    AnonymousMapCluster(
      coordinate: try Coordinate(latitude: latitude, longitude: longitude),
      count: statusCounts.values.reduce(0, +),
      statusCounts: statusCounts,
      member: member,
      members: members)
  }

  private func expectClusterKeys(_ response: ContractJSON) {
    let cellKeys: Set<String> = [
      "latitude", "longitude", "count", "statusCounts", "applicationId",
    ]
    for cell in response.elements {
      let stacked = cell["applicationIds"] != nil
      expectKeys(cell, read: stacked ? cellKeys.union(["applicationIds"]) : cellKeys)
      let members = (cell["applicationIds"]?.elements ?? []) + [cell["applicationId"] ?? .null]
      for member in members where member != .null {
        let slug: Set<String> = member["authoritySlug"] != nil ? ["authoritySlug"] : []
        expectKeys(member, read: slug.union(["authority", "name"]))
      }
    }
  }

  private func publicApplication() throws -> PlanningApplication {
    let received = try contractDay("2026-01-15")
    return PlanningApplication(
      id: PlanningApplicationId(authority: "301", name: "24/00123/FUL"),
      reference: ApplicationReference("24/00123/FUL"),
      authority: LocalAuthority(code: "301", name: "Croydon", slug: "croydon"),
      status: .permitted,
      receivedDate: received,
      description: "Loft conversion with rear dormer and solar panels",
      address: "1 Example Street, Exampleton",
      location: try Coordinate(latitude: 52.206, longitude: 0.122),
      portalUrl: URL(string: "https://planning.example.org/24-00123-FUL"),
      statusHistory: [
        StatusEvent(status: .undecided, date: received),
        StatusEvent(status: .permitted, date: try contractDay("2026-03-12")),
      ]
    )
  }
}
