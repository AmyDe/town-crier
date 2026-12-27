import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierPresentation

private let kBase =
  "This will permanently delete your account and all associated data. This action cannot be undone."
private let kWebsite =
  "Your website subscription ends straight away, without a refund. If you're due one, email "
  + "support@towncrierapp.uk before you delete."
private let kWebsiteLifetime = "You'll lose Pro Lifetime, and we won't refund it."
private let kAppStore =
  "This doesn't cancel your App Store subscription. Cancel it with Apple first, or you'll keep paying."

@MainActor
private func makeSettings(
  _ source: SubscriptionSource?,
  autoRenews: Bool = true,
  tier: SubscriptionTier = .pro,
  entitlement: SubscriptionEntitlement? = nil
) -> (SettingsViewModel, SpyUserProfileRepository) {
  let subscriptionSpy = SpySubscriptionService()
  subscriptionSpy.currentEntitlementResult = entitlement
  let profile = ServerProfile(
    userId: "auth0|x",
    tier: tier,
    pushEnabled: true,
    digestDay: .monday,
    emailDigestEnabled: true,
    subscriptionSource: source,
    subscriptionAutoRenew: autoRenews
  )
  let profileSpy = SpyUserProfileRepository()
  profileSpy.createResult = .success(profile)
  profileSpy.fetchResult = .success(profile)
  let sut = SettingsViewModel(
    authService: SpyAuthenticationService(),
    subscriptionService: subscriptionSpy,
    userProfileRepository: profileSpy,
    appVersionProvider: SpyAppVersionProvider(),
    notificationService: SpyNotificationService()
  )
  return (sut, profileSpy)
}

@Suite("Delete account warning")
@MainActor
struct DeletionWarningTests {
  @Test(arguments: [
    (SubscriptionSource.stripe, true, kWebsite),
    (.stripe, false, kWebsite),
    (.stripeLifetime, false, kWebsiteLifetime),
    (.apple, true, kAppStore),
  ])
  func warnsAboutThePlan(source: SubscriptionSource, autoRenews: Bool, warning: String) async {
    let (sut, _) = makeSettings(source, autoRenews: autoRenews)

    await sut.load()

    #expect(sut.deletionMessage == "\(kBase)\n\n\(warning)")
  }

  @Test(arguments: [
    (nil, false),
    (.apple, false),
    (.appleLifetime, false),
    (.google, true),
    (.google, false),
    (.googleLifetime, false),
    (.offerCode, false),
    (.admin, false),
    (.elsewhere, true),
  ] as [(SubscriptionSource?, Bool)])
  func saysNothingExtra(source: SubscriptionSource?, autoRenews: Bool) async {
    let (sut, _) = makeSettings(source, autoRenews: autoRenews)

    await sut.load()

    #expect(sut.deletionMessage == kBase)
  }

  @Test func saysNothingExtraBeforeTheProfileLoads() {
    let (sut, _) = makeSettings(.stripe)

    #expect(sut.deletionMessage == kBase)
  }

  @Test func websiteSubscriberWithALiveAppleSubscriptionGetsBothWarnings() async {
    let (sut, _) = makeSettings(.stripe, entitlement: .proMonthlyActive)

    await sut.load()

    #expect(sut.deletionMessage == "\(kBase)\n\n\(kWebsite)\n\n\(kAppStore)")
  }

  @Test func keepsTheWarningWhenALaterProfileReadFails() async {
    let (sut, profileSpy) = makeSettings(.stripe)
    await sut.load()
    profileSpy.fetchResult = .failure(DomainError.networkUnavailable)

    await sut.load()

    #expect(sut.deletionMessage == "\(kBase)\n\n\(kWebsite)")
  }

  @Test func dropsTheWarningAfterSignOut() async {
    let (sut, _) = makeSettings(.stripe)
    await sut.load()

    await sut.logout()

    #expect(sut.deletionMessage == kBase)
  }
}
