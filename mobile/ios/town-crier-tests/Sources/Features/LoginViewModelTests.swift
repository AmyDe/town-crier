import Testing
import TownCrierDomain

@testable import TownCrierPresentation

@Suite("LoginViewModel")
@MainActor
struct LoginViewModelTests {
  private func makeSUT() -> (LoginViewModel, SpyAuthenticationService) {
    let spy = SpyAuthenticationService()
    let sut = LoginViewModel(authService: spy)
    return (sut, spy)
  }

  // MARK: - Initial state

  @Test func init_isNotLoading() {
    let (sut, _) = makeSUT()
    #expect(!sut.isLoading)
  }

  @Test func init_hasNoError() {
    let (sut, _) = makeSUT()
    #expect(sut.error == nil)
  }

  @Test func init_isNotAuthenticated() {
    let (sut, _) = makeSUT()
    #expect(!sut.isAuthenticated)
  }

  @Test func init_hasNoSession() {
    let (sut, _) = makeSUT()
    #expect(sut.session == nil)
  }

  // MARK: - Login

  @Test func login_setsIsLoadingTrue_thenFalse() async {
    let (sut, spy) = makeSUT()
    spy.loginResult = .success(.valid)

    await sut.login()

    #expect(!sut.isLoading)
  }

  @Test func login_setsSession_onSuccess() async {
    let (sut, spy) = makeSUT()
    spy.loginResult = .success(.valid)

    await sut.login()

    #expect(sut.session == .valid)
    #expect(sut.isAuthenticated)
  }

  @Test func login_callsAuthServiceLogin() async {
    let (sut, spy) = makeSUT()
    spy.loginResult = .success(.valid)

    await sut.login()

    #expect(spy.loginCallCount == 1)
  }

  @Test(arguments: [AuthScreen.logIn, .signUp])
  func login_startsAtTheRequestedScreen(_ screen: AuthScreen) async {
    let (sut, spy) = makeSUT()

    await sut.login(startingAt: screen)

    #expect(spy.loginCalls == [screen])
  }

  @Test func login_withoutAScreen_startsAtLogIn() async {
    let (sut, spy) = makeSUT()

    await sut.login()

    #expect(spy.loginCalls == [.logIn])
  }

  @Test func login_setsError_onFailure() async {
    let (sut, spy) = makeSUT()
    spy.loginResult = .failure(DomainError.authenticationFailed("cancelled"))

    await sut.login()

    #expect(sut.error == .authenticationFailed("cancelled"))
    #expect(!sut.isAuthenticated)
  }

  @Test func login_clearsError_beforeAttempt() async {
    let (sut, spy) = makeSUT()
    // First login fails
    spy.loginResult = .failure(DomainError.authenticationFailed("fail"))
    await sut.login()
    #expect(sut.error != nil)

    // Second login succeeds
    spy.loginResult = .success(.valid)
    await sut.login()

    #expect(sut.error == nil)
  }

  // MARK: - Logout

  @Test func logout_clearsSession() async {
    let (sut, spy) = makeSUT()
    spy.loginResult = .success(.valid)
    await sut.login()
    #expect(sut.isAuthenticated)

    await sut.logout()

    #expect(!sut.isAuthenticated)
    #expect(sut.session == nil)
  }

  @Test func logout_callsAuthServiceLogout() async {
    let (sut, spy) = makeSUT()
    spy.loginResult = .success(.valid)
    await sut.login()

    await sut.logout()

    #expect(spy.logoutCallCount == 1)
  }

  @Test func logout_setsError_onFailure() async {
    let (sut, spy) = makeSUT()
    spy.loginResult = .success(.valid)
    await sut.login()
    spy.logoutResult = .failure(DomainError.logoutFailed("network"))

    await sut.logout()

    #expect(sut.error == .logoutFailed("network"))
  }

  @Test func endSession_clearsSessionWithoutCallingAuthService() async {
    let (sut, spy) = makeSUT()
    spy.loginResult = .success(.valid)
    await sut.login()
    spy.logoutResult = .failure(DomainError.logoutFailed("cancelled"))

    sut.endSession()

    #expect(!sut.isAuthenticated)
    #expect(spy.logoutCallCount == 0)
    #expect(sut.error == nil)
  }

  // MARK: - Check existing session

  @Test func checkExistingSession_setsSession_whenAvailable() async {
    let (sut, spy) = makeSUT()
    spy.currentSessionResult = .valid

    await sut.checkExistingSession()

    #expect(sut.isAuthenticated)
    #expect(sut.session == .valid)
  }

  @Test func checkExistingSession_remainsUnauthenticated_whenNoSession() async {
    let (sut, spy) = makeSUT()
    spy.currentSessionResult = nil

    await sut.checkExistingSession()

    #expect(!sut.isAuthenticated)
  }

  @Test func checkExistingSession_refreshesExpiredSession() async {
    let (sut, spy) = makeSUT()
    spy.currentSessionResult = .expired
    spy.refreshSessionResult = .success(.valid)

    await sut.checkExistingSession()

    #expect(spy.refreshSessionCallCount == 1)
    #expect(sut.session == .valid)
    #expect(sut.isAuthenticated)
  }

  @Test func checkExistingSession_clearsSession_whenRefreshFails() async {
    let (sut, spy) = makeSUT()
    spy.currentSessionResult = .expired
    spy.refreshSessionResult = .failure(DomainError.sessionExpired)

    await sut.checkExistingSession()

    #expect(!sut.isAuthenticated)
    #expect(sut.session == nil)
  }

  // MARK: - onAuthenticated callback

  @Test("login fires onAuthenticated callback on success")
  func login_firesOnAuthenticatedCallback_onSuccess() async {
    let (sut, spy) = makeSUT()
    spy.loginResult = .success(.valid)
    var callCount = 0
    sut.onAuthenticated = { callCount += 1 }

    await sut.login()

    #expect(callCount == 1)
  }

  @Test("login does NOT fire onAuthenticated callback on failure")
  func login_doesNotFireOnAuthenticated_onFailure() async {
    let (sut, spy) = makeSUT()
    spy.loginResult = .failure(DomainError.authenticationFailed("test failure"))
    var callCount = 0
    sut.onAuthenticated = { callCount += 1 }

    await sut.login()

    #expect(callCount == 0)
  }

  @Test("checkExistingSession fires onAuthenticated callback when session restored")
  func checkExistingSession_firesOnAuthenticated_whenRestored() async {
    let (sut, spy) = makeSUT()
    spy.currentSessionResult = .valid
    var callCount = 0
    sut.onAuthenticated = { callCount += 1 }

    await sut.checkExistingSession()

    #expect(callCount == 1)
  }

  @Test("checkExistingSession does NOT fire onAuthenticated when no session")
  func checkExistingSession_doesNotFireOnAuthenticated_whenNoSession() async {
    let (sut, spy) = makeSUT()
    spy.currentSessionResult = nil
    var callCount = 0
    sut.onAuthenticated = { callCount += 1 }

    await sut.checkExistingSession()

    #expect(callCount == 0)
  }
}
