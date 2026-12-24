import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierData

extension IOSContract {
  private static let profileKeys: Set<String> = [
    "userId", "pushEnabled", "digestDay", "emailDigestEnabled", "savedDecisionPush",
    "savedDecisionEmail", "tier", "subscriptionSource", "subscriptionAutoRenew",
    "subscriptionPeriodEnd", "appAccountToken",
  ]

  func verifyProfile(_ harness: ContractHarness) async throws {
    let repository = APIUserProfileRepository(apiClient: harness.apiClient)
    expectKeys(try harness.response(), read: Self.profileKeys)

    switch self {
    case .meGet:
      let profile = try await repository.fetch()
      try harness.expectSent("GET", "/v1/me")
      #expect(
        try profile
          == paidProfile(
            pushEnabled: true,
            digestDay: .wednesday,
            emailDigestEnabled: false,
            savedDecisionPush: false,
            savedDecisionEmail: true))
    case .meGetFree:
      let profile = try await repository.fetch()
      try harness.expectSent("GET", "/v1/me")
      #expect(
        profile
          == ServerProfile(
            userId: "auth0|contract-user",
            tier: .free,
            pushEnabled: false,
            digestDay: .friday,
            emailDigestEnabled: true,
            savedDecisionPush: true,
            savedDecisionEmail: false,
            subscriptionSource: nil,
            subscriptionAutoRenew: false,
            subscriptionPeriodEnd: nil,
            appAccountToken: nil))
    case .meUpdate:
      let profile = try await repository.update(
        pushEnabled: true,
        digestDay: .wednesday,
        emailDigestEnabled: true,
        savedDecisionPush: true,
        savedDecisionEmail: true)
      try harness.expectSent("PATCH", "/v1/me")
      try harness.expectBodyMatchesGolden()
      #expect(
        try profile
          == paidProfile(
            pushEnabled: true,
            digestDay: .wednesday,
            emailDigestEnabled: true,
            savedDecisionPush: true,
            savedDecisionEmail: true))
    case .meUpdateOff:
      let profile = try await repository.update(
        pushEnabled: false,
        digestDay: .friday,
        emailDigestEnabled: false,
        savedDecisionPush: false,
        savedDecisionEmail: false)
      try harness.expectSent("PATCH", "/v1/me")
      try harness.expectBodyMatchesGolden()
      #expect(
        try profile
          == paidProfile(
            pushEnabled: false,
            digestDay: .friday,
            emailDigestEnabled: false,
            savedDecisionPush: false,
            savedDecisionEmail: false))
    default:
      Issue.record("\(rawValue) is not a profile contract")
    }
  }

  private func paidProfile(
    pushEnabled: Bool,
    digestDay: DayOfWeek,
    emailDigestEnabled: Bool,
    savedDecisionPush: Bool,
    savedDecisionEmail: Bool
  ) throws -> ServerProfile {
    ServerProfile(
      userId: "auth0|contract-user",
      tier: .pro,
      pushEnabled: pushEnabled,
      digestDay: digestDay,
      emailDigestEnabled: emailDigestEnabled,
      savedDecisionPush: savedDecisionPush,
      savedDecisionEmail: savedDecisionEmail,
      subscriptionSource: .apple,
      subscriptionAutoRenew: true,
      subscriptionPeriodEnd: try contractTimestamp("2099-06-01T00:00:00Z"),
      appAccountToken: try #require(UUID(uuidString: "00000000-0000-4000-8000-0000000000b1"))
    )
  }
}
