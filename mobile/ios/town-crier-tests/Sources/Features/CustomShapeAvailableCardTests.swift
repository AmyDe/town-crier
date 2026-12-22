import Testing

@testable import TownCrierPresentation

@MainActor
@Suite("CustomShapeAvailableCard")
struct CustomShapeAvailableCardTests {

  // MARK: - Copy

  @Test func title_isActionLed() {
    #expect(CustomShapeAvailableCard.Copy.title == "Draw a custom shape")
  }

  @Test func benefits_explainsTheAlternativeToACircle() {
    #expect(
      CustomShapeAvailableCard.Copy.benefits
        == "Trace the exact area you want to watch, instead of a circle."
    )
  }

  @Test func accessibilityLabel_combinesTitleAndBenefits() {
    #expect(
      CustomShapeAvailableCard.Copy.accessibilityLabel
        == "Draw a custom shape. Trace the exact area you want to watch, instead of a circle."
    )
  }

  @Test func accessibilityHint_opensTheDrawingTool() {
    #expect(CustomShapeAvailableCard.Copy.accessibilityHint == "Opens the shape drawing tool")
  }

  // MARK: - View

  @Test func body_renders() {
    let sut = CustomShapeAvailableCard {}
    _ = sut.body
  }
}
