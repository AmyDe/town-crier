import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierData

extension IOSContract {
  private static let webhookKeys: Set<String> = [
    "url", "format", "status", "disabledReason", "paused", "createdAt", "lastSuccessAt",
    "lastFailureAt", "lastFailureReason", "lastFailureStatus",
  ]

  private static let webhookURL = "https://hooks.example.org/town-crier"
  private static let fakeSecret = "tcwh_contract-fake-secret-not-a-real-value00"

  func verifyWebhook(_ harness: ContractHarness) async throws {
    let repository = APIWebhookRepository(apiClient: harness.apiClient)

    switch self {
    case .webhookGet:
      let webhook = try await repository.fetch()
      try harness.expectSent("GET", "/v1/me/webhook")
      expectKeys(try harness.response(), read: Self.webhookKeys)
      #expect(
        try webhook
          == deliveredWebhook(
            url: Self.webhookURL, format: .slack, status: .disabled, disabledReason: .failures))
    case .webhookCreate:
      let result = try await repository.save(url: Self.webhookURL, format: .json)
      try harness.expectSent("PUT", "/v1/me/webhook")
      try harness.expectBodyMatchesGolden()
      expectKeys(try harness.response(), read: Self.webhookKeys.union(["secret"]))
      #expect(
        try result
          == WebhookSaveResult(webhook: newWebhook(), secret: Self.fakeSecret))
    case .webhookReplace:
      let url = "\(Self.webhookURL)-2"
      let result = try await repository.save(url: url, format: .discord)
      try harness.expectSent("PUT", "/v1/me/webhook")
      try harness.expectBodyMatchesGolden()
      expectKeys(try harness.response(), read: Self.webhookKeys)
      #expect(
        try result
          == WebhookSaveResult(
            webhook: deliveredWebhook(
              url: url, format: .discord, status: .active, disabledReason: nil),
            secret: nil))
    case .webhookDelete:
      try await repository.remove()
      try harness.expectSent("DELETE", "/v1/me/webhook")
      try harness.expectNoBody()
    case .webhookSecret:
      let secret = try await repository.rotateSecret()
      try harness.expectSent("POST", "/v1/me/webhook/secret")
      try harness.expectNoBody()
      expectKeys(try harness.response(), read: ["secret"])
      #expect(secret == Self.fakeSecret)
    case .webhookTest:
      let result = try await repository.sendTest()
      try harness.expectSent("POST", "/v1/me/webhook/test")
      try harness.expectNoBody()
      expectKeys(try harness.response(), read: ["delivered", "status", "failureReason"])
      #expect(
        result == WebhookTestResult(delivered: false, status: 500, failureReason: .httpStatus))
    default:
      Issue.record("\(rawValue) is not a webhook contract")
    }
  }

  private func newWebhook() throws -> Webhook {
    Webhook(
      url: Self.webhookURL,
      format: .json,
      status: .active,
      disabledReason: nil,
      isPaused: false,
      createdAt: try contractTimestamp("2026-05-01T09:00:00Z"),
      lastSuccessAt: nil,
      lastFailureAt: nil,
      lastFailureReason: nil,
      lastFailureStatus: nil)
  }

  private func deliveredWebhook(
    url: String,
    format: WebhookFormat,
    status: WebhookStatus,
    disabledReason: WebhookDisabledReason?
  ) throws -> Webhook {
    Webhook(
      url: url,
      format: format,
      status: status,
      disabledReason: disabledReason,
      isPaused: false,
      createdAt: try contractTimestamp("2026-05-01T09:00:00Z"),
      lastSuccessAt: try contractTimestamp("2026-05-02T10:15:30Z"),
      lastFailureAt: try contractTimestamp("2026-05-03T10:15:30Z"),
      lastFailureReason: .httpStatus,
      lastFailureStatus: 502)
  }
}
