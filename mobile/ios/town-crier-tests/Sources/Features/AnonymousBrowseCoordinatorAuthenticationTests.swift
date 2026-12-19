import Testing
import TownCrierDomain

@testable import TownCrierPresentation

@Suite("AnonymousBrowseCoordinator authentication handoff")
@MainActor
struct AnonymousBrowseCoordinatorAuthenticationTests {
  private func makeSUT(
    persistedState: AnonymousBrowseState? = nil
  ) -> (AnonymousBrowseCoordinator, AuthScreenRecorder) {
    let stateRepository = SpyAnonymousBrowseStateRepository()
    stateRepository.loadResult = persistedState
    let sut = AnonymousBrowseCoordinator(
      geocoder: SpyPostcodeGeocoder(),
      stateRepository: stateRepository,
      applicationsRepository: SpyAnonymousApplicationsRepository(),
      detailRepository: SpyAnonymousApplicationDetailRepository(),
      deviceLocalZoneRepository: SpyDeviceLocalZoneRepository(),
      appVersionProvider: SpyAppVersionProvider()
    )
    let recorder = AuthScreenRecorder()
    sut.onRequestAuthentication = { recorder.screens.append($0) }
    return (sut, recorder)
  }

  @Test func welcomeViewModel_signIn_requestsTheLogInScreen() {
    let (sut, recorder) = makeSUT()

    sut.makeWelcomeViewModel().signIn()

    #expect(recorder.screens == [.logIn])
  }

  @Test(arguments: [AuthScreen.logIn, .signUp])
  func requestAuthentication_forwardsTheScreen(_ screen: AuthScreen) {
    let (sut, recorder) = makeSUT()

    sut.requestAuthentication(startingAt: screen)

    #expect(recorder.screens == [screen])
  }

  @Test(arguments: [AuthScreen.logIn, .signUp])
  func applicationListViewModel_forwardsTheScreen(_ screen: AuthScreen) throws {
    let state = AnonymousBrowseState(
      postcode: try Postcode("CB1 2AD"),
      coordinate: .cambridge,
      radiusMetres: 2000,
      createdAt: .distantPast)
    let (sut, recorder) = makeSUT(persistedState: state)
    let listViewModel = try #require(sut.makeApplicationListViewModel())

    listViewModel.requestAuthentication(startingAt: screen)

    #expect(recorder.screens == [screen])
  }

  @Test(arguments: [AuthScreen.logIn, .signUp])
  func deviceLocalZoneListViewModel_forwardsTheScreen(_ screen: AuthScreen) {
    let (sut, recorder) = makeSUT()

    sut.makeDeviceLocalZoneListViewModel().requestAuthentication(startingAt: screen)

    #expect(recorder.screens == [screen])
  }
}

@MainActor
private final class AuthScreenRecorder {
  var screens: [AuthScreen] = []
}
