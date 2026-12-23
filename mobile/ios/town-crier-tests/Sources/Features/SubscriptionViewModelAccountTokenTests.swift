import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierData
@testable import TownCrierPresentation

@Suite("SubscriptionViewModel — App Store account token")
@MainActor
struct SubscriptionViewModelAccountTokenTests {
  private let token = UUID(uuidString: "0b7a2c4e-1111-4222-8333-944445555666")

  private func makeSUT(
    profile: Result<ServerProfile?, Error>
  ) -> (SubscriptionViewModel, SpySubscriptionService) {
    let subscriptionSpy = SpySubscriptionService()
    let profileSpy = SpyUserProfileRepository()
    profileSpy.fetchResult = profile
    let sut = SubscriptionViewModel(
      subscriptionService: subscriptionSpy,
      authenticationService: SpyAuthenticationService(),
      userProfileRepository: profileSpy
    )
    return (sut, subscriptionSpy)
  }

  @Test func purchase_passesTheProfilesAccountToken() async {
    let (sut, spy) = makeSUT(
      profile: .success(
        ServerProfile(
          userId: "auth0|x",
          tier: .free,
          pushEnabled: true,
          digestDay: .monday,
          emailDigestEnabled: true,
          appAccountToken: token
        )))
    await sut.loadProducts()

    await sut.purchase(productId: "uk.towncrierapp.pro.monthly")

    #expect(spy.purchaseCalls == ["uk.towncrierapp.pro.monthly"])
    #expect(spy.purchaseTokens == [token])
  }

  @Test func purchase_goesAhead_whenTheProfileCannotBeLoaded() async {
    let (sut, spy) = makeSUT(profile: .failure(DomainError.networkUnavailable))
    await sut.loadProducts()

    await sut.purchase(productId: "uk.towncrierapp.pro.monthly")

    #expect(spy.purchaseTokens == [nil])
    #expect(sut.error == nil)
  }

  @Test func loadProducts_doesNotWaitForeverForTheProfile() async {
    let spy = SpySubscriptionService()
    spy.availableProductsResult = .success([.pro])
    let profileSpy = SpyUserProfileRepository()
    profileSpy.fetchDelay = .seconds(60)
    let sut = SubscriptionViewModel(
      subscriptionService: spy,
      authenticationService: SpyAuthenticationService(),
      userProfileRepository: profileSpy,
      profileTimeout: .milliseconds(10)
    )

    await sut.loadProducts()

    #expect(sut.proOptions == [.pro])
    #expect(!sut.isLoading)
  }

  @Test func purchaseOptions_carryTheAccountToken() throws {
    let value = try #require(token)

    #expect(
      StoreKitSubscriptionService.purchaseOptions(appAccountToken: value)
        == [.appAccountToken(value)])
    #expect(StoreKitSubscriptionService.purchaseOptions(appAccountToken: nil).isEmpty)
  }
}
