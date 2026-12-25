import Foundation
import Testing

/// Every contract in `routes.json` that lists `ios`. The raw value is its name.
enum IOSContract: String, CaseIterable {
  case meGet = "me-get"
  case meGetFree = "me-get-free"
  case meUpdate = "me-update"
  case meUpdateOff = "me-update-off"
  case zonePreferencesGet = "zone-preferences-get"
  case zonePreferencesSave = "zone-preferences-save"
  case zonePreferencesSaveMixed = "zone-preferences-save-mixed"
  case zoneList = "zone-list"
  case zoneCreate = "zone-create"
  case zoneCreateShape = "zone-create-shape"
  case zoneCreateAlertsOff = "zone-create-alerts-off"
  case zoneCreateWorkTags = "zone-create-work-tags"
  case zoneUpdate = "zone-update"
  case zoneUpdateShape = "zone-update-shape"
  case zoneUpdateAlertsOff = "zone-update-alerts-off"
  case zoneUpdateWorkTags = "zone-update-work-tags"
  case zoneApplicationList = "zone-application-list"
  case savedApplicationList = "saved-application-list"
  case savedApplicationSaveLegacy = "saved-application-save-legacy"
  case webhookGet = "webhook-get"
  case webhookCreate = "webhook-create"
  case webhookReplace = "webhook-replace"
  case webhookDelete = "webhook-delete"
  case webhookSecret = "webhook-secret"
  case webhookTest = "webhook-test"
  case publicNearPoint = "public-near-point"
  case publicClusters = "public-clusters"
  case publicApplicationBySlug = "public-application-by-slug"
  case deviceTokenRegister = "device-token-register-ios"
  case deviceTokenRemove = "device-token-remove"

  /// The golden files the test reads. A golden added to or removed from a
  /// contract must be reflected here and in its test.
  var goldens: (request: Bool, response: Bool) {
    switch self {
    case .meGet, .meGetFree, .zonePreferencesGet, .zoneList, .zoneApplicationList,
      .savedApplicationList, .webhookGet, .publicNearPoint, .publicClusters,
      .publicApplicationBySlug:
      (request: false, response: true)
    case .zoneCreateAlertsOff, .savedApplicationSaveLegacy, .webhookDelete, .deviceTokenRegister,
      .deviceTokenRemove:
      (request: true, response: false)
    case .meUpdate, .meUpdateOff, .zonePreferencesSave, .zonePreferencesSaveMixed, .zoneCreate,
      .zoneCreateShape, .zoneCreateWorkTags, .zoneUpdate, .zoneUpdateShape,
      .zoneUpdateAlertsOff, .zoneUpdateWorkTags, .webhookCreate, .webhookReplace,
      .webhookSecret, .webhookTest:
      (request: true, response: true)
    }
  }

  func verify() async throws {
    let harness = try ContractHarness(name: rawValue)
    switch self {
    case .meGet, .meGetFree, .meUpdate, .meUpdateOff:
      try await verifyProfile(harness)
    case .zonePreferencesGet, .zonePreferencesSave, .zonePreferencesSaveMixed:
      try await verifyZonePreferences(harness)
    case .zoneList:
      try await verifyZoneList(harness)
    case .zoneCreate, .zoneCreateShape, .zoneCreateAlertsOff, .zoneCreateWorkTags:
      try await verifyZoneCreate(harness)
    case .zoneUpdate, .zoneUpdateShape, .zoneUpdateAlertsOff, .zoneUpdateWorkTags:
      try await verifyZoneUpdate(harness)
    case .zoneApplicationList:
      try await verifyZoneApplicationList(harness)
    case .savedApplicationList:
      try await verifySavedApplicationList(harness)
    case .savedApplicationSaveLegacy:
      try await verifySavedApplicationSaveLegacy(harness)
    case .webhookGet, .webhookCreate, .webhookReplace, .webhookDelete, .webhookSecret,
      .webhookTest:
      try await verifyWebhook(harness)
    case .publicNearPoint, .publicClusters, .publicApplicationBySlug, .deviceTokenRegister,
      .deviceTokenRemove:
      try await verifyPublicOrDeviceToken(harness)
    }
  }

  private func verifyPublicOrDeviceToken(_ harness: ContractHarness) async throws {
    switch self {
    case .deviceTokenRegister, .deviceTokenRemove:
      try await verifyDeviceToken(harness)
    default:
      try await verifyPublic(harness)
    }
  }
}

@Suite("API contract goldens")
struct APIContractTests {
  private static let listed = (try? ContractGoldens.iosContractNames()) ?? []

  @Test("iOS matches the golden", arguments: listed)
  func contract(name: String) async throws {
    let contract = try #require(
      IOSContract(rawValue: name),
      """
      routes.json lists contract '\(name)' for ios but no iOS test covers it. \
      Add a case to IOSContract in APIContractTests.swift.
      """
    )
    #expect(ContractGoldens.exists("\(name).request.json") == contract.goldens.request)
    #expect(ContractGoldens.exists("\(name).response.json") == contract.goldens.response)

    try await contract.verify()
  }

  @Test("the iOS tests and routes.json list the same contracts")
  func completeness() throws {
    let listed = try ContractGoldens.iosContractNames()
    let covered = Set(IOSContract.allCases.map(\.rawValue))

    #expect(
      Set(listed).subtracting(covered).isEmpty,
      "contracts in routes.json with no iOS test: \(Set(listed).subtracting(covered).sorted())"
    )
    #expect(
      covered.subtracting(listed).isEmpty,
      "iOS tests for contracts routes.json no longer lists: \(covered.subtracting(listed).sorted())"
    )
  }
}
