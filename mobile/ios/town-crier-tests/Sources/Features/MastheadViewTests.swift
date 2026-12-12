import SwiftUI
import Testing

@testable import TownCrierPresentation

/// ``MastheadView`` is the Public Notice masthead treatment: a wordmark
/// small-caps title over a double rule.
@Suite("MastheadView")
@MainActor
struct MastheadViewTests {

  @Test func title_isExposedVerbatim() {
    let sut = MastheadView(title: "Applications")

    #expect(sut.title == "Applications")
  }

  @Test func body_rendersWithoutCrashing() {
    _ = AnyView(MastheadView(title: "Applications"))
  }
}
