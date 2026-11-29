import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierPresentation

@Suite("WebhookViewModel secret visibility")
@MainActor
struct WebhookViewModelSecretVisibilityTests {
  private let repository = SpyWebhookRepository()

  private func makeSUT(format: WebhookFormat?) async -> WebhookViewModel {
    repository.fetchResult = .success(.fixture(format: format))
    let sut = WebhookViewModel(
      repository: repository,
      clipboard: SpyClipboardWriter(),
      tier: .pro,
      onViewPlans: {}
    )
    await sut.load()
    return sut
  }

  @Test("a Slack or Discord secret starts collapsed", arguments: [
    WebhookFormat.slack, .discord,
  ])
  func rotate_slackOrDiscord_isCollapsed(format: WebhookFormat) async {
    let sut = await makeSUT(format: format)
    repository.rotateSecretResult = .success("whsec_one")

    await sut.rotateSecret()

    #expect(sut.revealedSecret == "whsec_one")
    #expect(!sut.showsSecret)
  }

  @Test("a JSON or Other secret shows immediately", arguments: [
    WebhookFormat?.some(.json), nil,
  ])
  func rotate_jsonOrOther_isShown(format: WebhookFormat?) async {
    let sut = await makeSUT(format: format)
    repository.rotateSecretResult = .success("whsec_one")

    await sut.rotateSecret()

    #expect(sut.showsSecret)
  }

  @Test("no secret means nothing to show")
  func noSecret_isNotShown() async {
    let sut = await makeSUT(format: .json)

    #expect(!sut.showsSecret)
  }

  @Test("revealSecret expands a collapsed secret")
  func revealSecret_expands() async {
    let sut = await makeSUT(format: .slack)
    repository.rotateSecretResult = .success("whsec_one")
    await sut.rotateSecret()

    sut.revealSecret()

    #expect(sut.showsSecret)
  }

  @Test("rotating again collapses a Slack secret until revealed")
  func rotate_afterReveal_collapsesAgain() async {
    let sut = await makeSUT(format: .slack)
    repository.rotateSecretResult = .success("whsec_one")
    await sut.rotateSecret()
    sut.revealSecret()
    repository.rotateSecretResult = .success("whsec_two")

    await sut.rotateSecret()

    #expect(!sut.showsSecret)
  }

  @Test("saving a new Slack webhook collapses its secret")
  func save_slack_isCollapsed() async {
    let saved = Webhook.fixture(format: .slack)
    repository.fetchResult = .success(nil)
    repository.saveResult = .success(WebhookSaveResult(webhook: saved, secret: "whsec_new"))
    let sut = WebhookViewModel(
      repository: repository, clipboard: SpyClipboardWriter(), tier: .pro, onViewPlans: {})
    await sut.load()
    sut.urlText = saved.url
    sut.format = .slack

    await sut.save()

    #expect(sut.revealedSecret == "whsec_new")
    #expect(!sut.showsSecret)
  }

  @Test("changing the format follows the current format until revealed")
  func formatChange_followsCurrentFormat() async {
    let sut = await makeSUT(format: .json)
    repository.rotateSecretResult = .success("whsec_one")
    await sut.rotateSecret()

    sut.format = .discord

    #expect(!sut.showsSecret)

    sut.format = .json

    #expect(sut.showsSecret)
  }

  @Test("an expanded secret stays expanded when the format changes")
  func formatChange_afterReveal_staysExpanded() async {
    let sut = await makeSUT(format: .slack)
    repository.rotateSecretResult = .success("whsec_one")
    await sut.rotateSecret()
    sut.revealSecret()

    sut.format = .json
    sut.format = .discord

    #expect(sut.showsSecret)
  }

  @Test("reset clears the secret and the expanded state")
  func reset_clearsExpandedState() async {
    let sut = await makeSUT(format: .slack)
    repository.rotateSecretResult = .success("whsec_one")
    await sut.rotateSecret()
    sut.revealSecret()

    sut.reset()
    repository.rotateSecretResult = .success("whsec_two")
    await sut.rotateSecret()

    #expect(!sut.showsSecret)
  }

  @Test("revealSecret without a secret does nothing")
  func revealSecret_noSecret_staysHidden() async {
    let sut = await makeSUT(format: .slack)

    sut.revealSecret()
    repository.rotateSecretResult = .success("whsec_one")
    await sut.rotateSecret()

    #expect(!sut.showsSecret)
  }
}
