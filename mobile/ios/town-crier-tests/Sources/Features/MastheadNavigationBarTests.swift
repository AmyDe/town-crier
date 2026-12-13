import SwiftUI
import Testing

@testable import TownCrierPresentation

/// Smoke test for `View.mastheadNavigationBar()`. SwiftUI view trees aren't
/// introspectable here (no ViewInspector), so this only checks construction and render.
@Suite("View.mastheadNavigationBar")
@MainActor
struct MastheadNavigationBarTests {
  @Test func body_renders_onArbitraryContent() {
    let sut = ProbeContent()

    _ = sut.body
  }
}

private struct ProbeContent: View {
  var body: some View {
    Text("screen content")
      .navigationTitle("Probe")
      .mastheadNavigationBar()
  }
}
