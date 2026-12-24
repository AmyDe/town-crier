import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierPresentation

extension NotificationPreferencesViewModelTests {

  @Test func profileStateIsLoadingWithNoPreferencesBeforeLoad() {
    let (sut, _, _, _) = makeSUT()

    #expect(sut.profileState == .loading)
    #expect(sut.preferences?.savedDecisionPush == nil)
    #expect(sut.preferences?.savedDecisionEmail == nil)
    #expect(sut.preferences?.emailDigestEnabled == nil)
    #expect(sut.preferences?.digestDay == nil)
  }

  @Test func failedLoadIsReportedAsFailedState() async {
    let (sut, _, _, _) = makeSUT(profile: .failure(DomainError.networkUnavailable))

    await sut.load()

    #expect(sut.profileState == .failed(.networkUnavailable))
    #expect(sut.preferences?.savedDecisionPush == nil)
    #expect(sut.error == nil)
  }

  @Test func missingProfileIsARetryableFailure() async {
    let (sut, profileSpy, _, _) = makeSUT()
    profileSpy.fetchResult = .success(nil)

    await sut.load()

    guard case .failed(let error) = sut.profileState else {
      Issue.record("Expected failed state, got \(sut.profileState)")
      return
    }
    #expect(error.isRetryable)
  }

  @Test func requestPermissionKeepsTheLoadFailure() async {
    let (sut, _, _, _) = makeSUT(
      profile: .failure(DomainError.networkUnavailable),
      authorizationStatus: .notDetermined
    )
    await sut.load()

    await sut.requestPermission()

    #expect(sut.profileState == .failed(.networkUnavailable))
  }

  @Test(arguments: [CancellationError() as Error, URLError(.cancelled) as Error])
  func cancelledLoadStaysLoading(cancellation: Error) async {
    let (sut, _, _, _) = makeSUT(profile: .failure(cancellation))

    await sut.load()

    #expect(sut.profileState == .loading)
  }

  @Test func settersSendNothingWhileAReloadIsInFlight() async {
    let (sut, profileSpy, _, _) = makeSUT()
    await sut.load()
    profileSpy.onFetch = { await Self.toggleEverything(sut) }

    await sut.load()

    #expect(profileSpy.updateCalls.isEmpty)
  }

  @Test func supersededLoadDoesNotOverwriteANewerOne() async {
    let (sut, profileSpy, _, _) = makeSUT(profile: .success(Self.profile(digestDay: .monday)))
    profileSpy.onFetch = {
      profileSpy.onFetch = nil
      profileSpy.fetchResult = .success(Self.profile(digestDay: .friday))
      await sut.load()
    }

    await sut.load()

    #expect(sut.preferences?.digestDay == .friday)
  }

  @Test func updateFinishingAfterAReloadDoesNotOverwriteIt() async {
    let (sut, profileSpy, _, _) = makeSUT()
    await sut.load()
    profileSpy.updateResult = .success(Self.profile(digestDay: .sunday))
    profileSpy.onUpdate = {
      profileSpy.fetchResult = .success(Self.profile(digestDay: .friday))
      await sut.load()
    }

    await sut.setDigestDay(.sunday)

    #expect(sut.preferences?.digestDay == .friday)
  }

  static func toggleEverything(_ sut: NotificationPreferencesViewModel) async {
    await sut.setSavedDecisionPush(false)
    await sut.setSavedDecisionEmail(false)
    await sut.setEmailDigestEnabled(false)
    await sut.setDigestDay(.sunday)
  }

  @Test func settersSendNothingBeforeLoad() async {
    let (sut, profileSpy, _, _) = makeSUT()

    await Self.toggleEverything(sut)

    #expect(profileSpy.updateCalls.isEmpty)
  }

  @Test func settersSendNothingAfterFailedLoad() async {
    let (sut, profileSpy, _, _) = makeSUT(profile: .failure(DomainError.networkUnavailable))
    await sut.load()

    await Self.toggleEverything(sut)

    #expect(profileSpy.updateCalls.isEmpty)
  }

  @Test func settersSendNothingWhenThereIsNoProfile() async {
    let (sut, profileSpy, _, _) = makeSUT()
    profileSpy.fetchResult = .success(nil)
    await sut.load()

    await Self.toggleEverything(sut)

    #expect(profileSpy.updateCalls.isEmpty)
  }
}
