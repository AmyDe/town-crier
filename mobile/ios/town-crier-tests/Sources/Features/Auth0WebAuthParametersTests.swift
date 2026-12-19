import Testing
import TownCrierDomain

@testable import TownCrierData

@Suite("Auth0AuthenticationService.webAuthParameters")
struct Auth0WebAuthParametersTests {
  @Test func signUp_asksAuth0ForTheSignUpPage() {
    let parameters = Auth0AuthenticationService.webAuthParameters(startingAt: .signUp)

    #expect(parameters == ["screen_hint": "signup"])
  }

  @Test func logIn_sendsNoExtraParameters() {
    let parameters = Auth0AuthenticationService.webAuthParameters(startingAt: .logIn)

    #expect(parameters.isEmpty)
  }
}
