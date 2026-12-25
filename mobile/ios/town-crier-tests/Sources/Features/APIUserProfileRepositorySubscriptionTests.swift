import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierData

@Suite("APIUserProfileRepository — subscription fields")
struct APIUserProfileRepositorySubscriptionTests {
  private func profile(extra: String) throws -> ServerProfile {
    let json = """
      {"userId":"auth0|x","pushEnabled":true,"digestDay":"Monday","emailDigestEnabled":true,\
      "savedDecisionPush":true,"savedDecisionEmail":true,"tier":"Pro"\(extra)}
      """
    return try JSONDecoder().decode(ServerProfileDTO.self, from: Data(json.utf8)).toDomain()
  }

  @Test func decodesAllSubscriptionFields() throws {
    let sut = try profile(
      extra: #","subscriptionSource":"apple","subscriptionAutoRenew":true,"#
        + #""subscriptionPeriodEnd":"2026-07-11T12:00:00+00:00","#
        + #""appAccountToken":"0b7a2c4e-1111-4222-8333-944445555666""#)

    #expect(sut.subscriptionSource == .apple)
    #expect(sut.subscriptionAutoRenew)
    #expect(sut.subscriptionPeriodEnd == Date(timeIntervalSince1970: 1_783_771_200))
    #expect(sut.appAccountToken == UUID(uuidString: "0b7a2c4e-1111-4222-8333-944445555666"))
  }

  @Test(arguments: [
    ("apple_lifetime", SubscriptionSource.appleLifetime),
    ("google", .google),
    ("google_lifetime", .googleLifetime),
    ("stripe", .stripe),
    ("stripe_lifetime", .stripeLifetime),
    ("offer_code", .offerCode),
    ("admin", .admin),
    ("play_store", .elsewhere),
    ("", .elsewhere),
  ])
  func decodesEachSource(wire: String, expected: SubscriptionSource) throws {
    let sut = try profile(extra: #","subscriptionSource":"\#(wire)""#)

    #expect(sut.subscriptionSource == expected)
  }

  @Test(arguments: [
    "",
    #","subscriptionSource":null,"subscriptionAutoRenew":null,"#
      + #""subscriptionPeriodEnd":null,"appAccountToken":null"#,
    #","subscriptionPeriodEnd":"soon","#
      + #""appAccountToken":"not-a-uuid""#,
  ])
  func toleratesAbsentNullAndUnknownValues(extra: String) throws {
    let sut = try profile(extra: extra)

    #expect(sut.tier == .pro)
    #expect(sut.subscriptionSource == nil)
    #expect(!sut.subscriptionAutoRenew)
    #expect(sut.subscriptionPeriodEnd == nil)
    #expect(sut.appAccountToken == nil)
  }
}
