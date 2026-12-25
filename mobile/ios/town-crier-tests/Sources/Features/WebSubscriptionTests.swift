import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierPresentation

private func profile(_ tier: SubscriptionTier, _ source: SubscriptionSource?) -> ServerProfile {
  ServerProfile(
    userId: "auth0|x",
    tier: tier,
    pushEnabled: true,
    digestDay: .monday,
    emailDigestEnabled: true,
    subscriptionSource: source
  )
}

@Suite("SubscriptionViewModel — web subscriptions")
@MainActor
struct SubscriptionViewModelWebSourceTests {
  private let allProducts: [SubscriptionProduct] = [.personal, .pro, .proAnnual, .proLifetime]

  private func makeSUT(
    _ tier: SubscriptionTier, _ source: SubscriptionSource?
  ) async -> SubscriptionViewModel {
    let subscriptionSpy = SpySubscriptionService()
    subscriptionSpy.availableProductsResult = .success(allProducts)
    let profileSpy = SpyUserProfileRepository()
    profileSpy.fetchResult = .success(profile(tier, source))
    let sut = SubscriptionViewModel(
      subscriptionService: subscriptionSpy,
      authenticationService: SpyAuthenticationService(),
      userProfileRepository: profileSpy
    )
    await sut.loadProducts()
    return sut
  }

  @Test func stripePersonal_offersOnlyPro() async {
    let sut = await makeSUT(.personal, .stripe)

    #expect(sut.personalProducts.isEmpty)
    #expect(sut.proOptions == [.pro, .proAnnual, .proLifetime])
    #expect(sut.showsPurchaseButtons)
    #expect(sut.paymentNotice == PaymentNoticeCopy.website)
  }

  @Test func stripePro_offersOnlyLifetime() async {
    let sut = await makeSUT(.pro, .stripe)

    #expect(sut.personalProducts.isEmpty)
    #expect(sut.proOptions == [.proLifetime])
    #expect(sut.selectedProProduct == .proLifetime)
    #expect(sut.showsPurchaseButtons)
    #expect(sut.paymentNotice == PaymentNoticeCopy.website)
  }

  @Test func stripeLifetime_offersNothingToBuy() async {
    let sut = await makeSUT(.pro, .stripeLifetime)

    #expect(!sut.showsPurchaseButtons)
    #expect(sut.selectedProPeriod == .lifetime)
    #expect(sut.paymentNotice == nil)
  }

  @Test(arguments: [nil, .apple, .appleLifetime, .offerCode, .admin] as [SubscriptionSource?])
  func otherSources_offerEveryPlan(source: SubscriptionSource?) async {
    let sut = await makeSUT(.pro, source)

    #expect(sut.personalProducts == [.personal])
    #expect(sut.proOptions == [.pro, .proAnnual, .proLifetime])
    #expect(sut.showsPurchaseButtons)
    #expect(sut.paymentNotice == nil)
  }

  @Test func webPaymentNotice_hasNoLinkOrCallToAction() {
    #expect(PaymentNoticeCopy.website == "You pay through towncrierapp.uk.")
  }
}

@Suite("SettingsViewModel — web subscriptions")
@MainActor
struct SettingsViewModelWebSourceTests {
  private func makeSUT(
    _ tier: SubscriptionTier,
    _ source: SubscriptionSource?,
    entitlement: SubscriptionEntitlement? = nil,
    autoRenewing: Bool = false
  ) async -> SettingsViewModel {
    let subscriptionSpy = SpySubscriptionService()
    subscriptionSpy.currentEntitlementResult = entitlement
    subscriptionSpy.hasActiveAutoRenewingSubscriptionResult = autoRenewing
    let profileSpy = SpyUserProfileRepository()
    profileSpy.createResult = .success(profile(tier, source))
    profileSpy.fetchResult = .success(profile(tier, source))
    let sut = SettingsViewModel(
      authService: SpyAuthenticationService(),
      subscriptionService: subscriptionSpy,
      userProfileRepository: profileSpy,
      appVersionProvider: SpyAppVersionProvider(),
      notificationService: SpyNotificationService()
    )
    await sut.load()
    return sut
  }

  @Test func stripe_hidesManageSubscriptionAndSaysWhereTheUserPays() async {
    let sut = await makeSUT(.pro, .stripe)

    #expect(!sut.showsManageSubscription)
    #expect(sut.paymentNotice == PaymentNoticeCopy.website)
    #expect(!sut.isLifetime)
  }

  @Test func stripe_keepsManageSubscription_forALiveAppleSubscription() async {
    let sut = await makeSUT(.pro, .stripe, entitlement: .proMonthlyActive)

    #expect(sut.showsManageSubscription)
    #expect(sut.paymentNotice == PaymentNoticeCopy.website)
  }

  @Test func stripe_keepsManageSubscription_forARenewingSubscriptionBehindLifetime() async {
    let sut = await makeSUT(.pro, .stripe, entitlement: .proLifetime, autoRenewing: true)

    #expect(sut.showsManageSubscription)
  }

  @Test func stripeLifetime_isShownAsLifetime() async {
    let sut = await makeSUT(.pro, .stripeLifetime)

    #expect(sut.isLifetime)
    #expect(!SettingsView(viewModel: sut).showsViewPlansRow)
    #expect(sut.paymentNotice == nil)
  }

  @Test(arguments: [nil, .apple, .appleLifetime, .offerCode, .admin] as [SubscriptionSource?])
  func otherSources_areUnchanged(source: SubscriptionSource?) async {
    let sut = await makeSUT(.pro, source)

    #expect(sut.showsManageSubscription)
    #expect(sut.paymentNotice == nil)
    #expect(!sut.isLifetime)
  }

  @Test func logout_forgetsTheWebSubscription() async {
    let sut = await makeSUT(.pro, .stripe)

    await sut.logout()

    #expect(sut.paymentNotice == nil)
    #expect(sut.showsManageSubscription)
  }
}
