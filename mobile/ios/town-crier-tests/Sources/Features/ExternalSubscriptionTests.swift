import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierPresentation

private let kAllProducts: [SubscriptionProduct] = [.personal, .pro, .proAnnual, .proLifetime]
private let kAllTiers: [SubscriptionTier] = [.free, .personal, .pro]
private let kNotices: [(SubscriptionSource, String)] = [
  (.google, "You pay for this plan somewhere else. It is managed there."),
  (.elsewhere, "You pay for this plan somewhere else. It is managed there."),
]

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

@MainActor
private func makePaywall(
  _ tier: SubscriptionTier, _ source: SubscriptionSource?
) async -> SubscriptionViewModel {
  let subscriptionSpy = SpySubscriptionService()
  subscriptionSpy.availableProductsResult = .success(kAllProducts)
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

@MainActor
private func makeSettings(
  _ tier: SubscriptionTier,
  _ source: SubscriptionSource?,
  entitlement: SubscriptionEntitlement? = nil
) async -> SettingsViewModel {
  let subscriptionSpy = SpySubscriptionService()
  subscriptionSpy.currentEntitlementResult = entitlement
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

@Suite("Existing subscription sources — offers by tier")
@MainActor
struct ExistingSourceOfferTests {
  @Test(
    arguments: kAllTiers,
    [nil, .apple, .appleLifetime, .offerCode, .admin] as [SubscriptionSource?])
  func appStoreRules(tier: SubscriptionTier, source: SubscriptionSource?) async {
    let paywall = await makePaywall(tier, source)
    let settings = await makeSettings(tier, source)

    #expect(paywall.personalProducts + paywall.proOptions == kAllProducts)
    #expect(paywall.showsPurchaseButtons)
    #expect(paywall.selectedProPeriod == .annual)
    #expect(paywall.paymentNotice == nil)
    #expect(settings.paymentNotice == nil)
    #expect(settings.showsManageSubscription)
    #expect(!settings.isLifetime)
  }

  @Test(arguments: [
    (SubscriptionTier.free, [SubscriptionProduct.personal, .pro, .proAnnual, .proLifetime]),
    (.personal, [.pro, .proAnnual, .proLifetime]),
    (.pro, [.proLifetime]),
  ])
  func stripe(tier: SubscriptionTier, offered: [SubscriptionProduct]) async {
    let paywall = await makePaywall(tier, .stripe)
    let settings = await makeSettings(tier, .stripe)

    #expect(paywall.personalProducts + paywall.proOptions == offered)
    #expect(paywall.showsPurchaseButtons)
    #expect(paywall.paymentNotice == "You pay through towncrierapp.uk.")
    #expect(settings.paymentNotice == "You pay through towncrierapp.uk.")
    #expect(!settings.showsManageSubscription)
    #expect(!settings.isLifetime)
  }

  @Test(arguments: kAllTiers)
  func stripeLifetime(tier: SubscriptionTier) async {
    let paywall = await makePaywall(tier, .stripeLifetime)
    let settings = await makeSettings(tier, .stripeLifetime)

    #expect(paywall.personalProducts + paywall.proOptions == kAllProducts)
    #expect(!paywall.showsPurchaseButtons)
    #expect(paywall.selectedProPeriod == .lifetime)
    #expect(paywall.paymentNotice == nil)
    #expect(settings.paymentNotice == nil)
    #expect(settings.showsManageSubscription)
    #expect(settings.isLifetime)
  }
}

@Suite("Google Play and unrecognised subscription sources")
@MainActor
struct ExternalSourceOfferTests {
  @Test(arguments: kAllTiers, [SubscriptionSource.google, .elsewhere])
  func paywall_offersNoRenewingPlan(tier: SubscriptionTier, source: SubscriptionSource) async {
    let sut = await makePaywall(tier, source)

    #expect(sut.personalProducts.isEmpty)
    #expect(sut.proOptions == [.proLifetime])
    #expect(sut.selectedProProduct == .proLifetime)
    #expect(sut.showsPurchaseButtons)
  }

  @Test(arguments: kNotices)
  func saysWhereTheUserPays(source: SubscriptionSource, notice: String) async {
    let paywall = await makePaywall(.pro, source)
    let settings = await makeSettings(.pro, source)

    #expect(paywall.paymentNotice == notice)
    #expect(settings.paymentNotice == notice)
    #expect(!settings.showsManageSubscription)
    #expect(!settings.isLifetime)
  }

  @Test(arguments: [SubscriptionSource.google, .elsewhere])
  func keepsManageSubscription_forALiveAppleSubscription(source: SubscriptionSource) async {
    let sut = await makeSettings(.pro, source, entitlement: .proMonthlyActive)

    #expect(sut.showsManageSubscription)
  }

  @Test func googleLifetime_offersNothingToBuy() async {
    let paywall = await makePaywall(.pro, .googleLifetime)
    let settings = await makeSettings(.pro, .googleLifetime)

    #expect(!paywall.showsPurchaseButtons)
    #expect(paywall.selectedProPeriod == .lifetime)
    #expect(paywall.paymentNotice == nil)
    #expect(settings.paymentNotice == nil)
    #expect(settings.isLifetime)
    #expect(!SettingsView(viewModel: settings).showsViewPlansRow)
    #expect(settings.showsManageSubscription)
  }
}
